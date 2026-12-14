/*******************************************************************************
 * Copyright (c) 2025 Genome Research Ltd.
 *
 * Author: Sendu Bala <sb10@sanger.ac.uk>
 *
 * Permission is hereby granted, free of charge, to any person obtaining
 * a copy of this software and associated documentation files (the
 * "Software"), to deal in the Software without restriction, including
 * without limitation the rights to use, copy, modify, merge, publish,
 * distribute, sublicense, and/or sell copies of the Software, and to
 * permit persons to whom the Software is furnished to do so, subject to
 * the following conditions:
 *
 * The above copyright notice and this permission notice shall be included
 * in all copies or substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
 * EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
 * MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
 * IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY
 * CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,
 * TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
 * SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
 ******************************************************************************/

package mysql

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/guregu/null/v5"
	"github.com/wtsi-hgi/tt/database"
)

const (
	ErrNoUser              = database.Error("No User found")
	ErrInvalidSubscription = database.Error("No User or Thing found for subscription")
	ErrNoThing             = database.Error("No Thing found")
)

const createUser = `INSERT INTO users (name, email) VALUES (?, ?)`

// CreateUser creates a new user with the given name and email. The returned
// user will have its ID set.
func (m *DB) CreateUser(name, email string) (*database.User, error) {
	id, err := createRow(m.pool, createUser, name, email)
	if err != nil {
		return nil, err
	}

	return &database.User{
		ID:    id,
		Name:  name,
		Email: email,
	}, nil
}

type executor interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func createRow(db executor, sql string, args ...any) (uint32, error) {
	result, err := db.Exec(sql, args...)
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return uint32(id), nil //nolint: gosec // sql is a 32bit int
}

const getUserByName = `
SELECT id, name, email
FROM users
WHERE name = ?
`

// GetUserByName returns the user with the given name.
func (m *DB) GetUserByName(name string) (*database.User, error) {
	rows, err := m.pool.Query(getUserByName, name)
	if err != nil {
		return nil, err
	}

	return scanRowForUser(rows)
}

const getUserByID = `
SELECT id, name, email
FROM users
WHERE id = ?
`

// GetUserByID returns the user with the given user ID.
func (m *DB) GetUserByID(id uint32) (*database.User, error) {
	rows, err := m.pool.Query(getUserByID, id)
	if err != nil {
		return nil, err
	}

	return scanRowForUser(rows)
}

func scanRowForUser(rows *sql.Rows) (*database.User, error) {
	defer rows.Close()

	if gotRow := rows.Next(); !gotRow {
		return nil, ErrNoUser
	}

	var user database.User

	if err := rows.Scan(
		&user.ID,
		&user.Name,
		&user.Email,
	); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &user, nil
}

const getSubscriberByThing = `
SELECT user_id, thing_id
FROM subscribers
WHERE thing_id = ?
`

// Get subscribers returns a list of subscribers to a given thing, given that things ID.
func (m *DB) GetSubscribers(thingID uint32) ([]database.Subscriber, error) {
	rows, err := m.pool.Query(getSubscriberByThing, thingID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var subscribers []database.Subscriber

	for rows.Next() {
		var subscriber database.Subscriber

		if err = rows.Scan(
			&subscriber.UserID,
			&subscriber.ThingID,
		); err != nil {
			return nil, err
		}

		subscribers = append(subscribers, subscriber)
	}

	if err = rows.Close(); err != nil {
		return nil, err
	}

	return subscribers, rows.Err()
}

const createThing = `
INSERT INTO things (
  creator_id, address, type, created, description, reason, remove, license, ` +
	`version, name, url, download_method, request_source, creation_date, warned1, warned2
) VALUES (
  ?,?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0
)
`

const createSubscription = `
INSERT INTO subscribers (
  user_id, thing_id
) VALUES (
  ?, ?
)
`

// CreateThing creates a new thing with the given details. The returned thing
// will have its ID set to an auto-increment value, and Created time set to now.
// The supplied Creator must match the Name of an existing User, and will be
// recored as a Subscriber of the new Thing.
func (m *DB) CreateThing(args database.CreateThingParams) (*database.Thing, error) { //nolint:funlen
	created := time.Now()

	tx, err := m.pool.Begin()
	if err != nil {
		return nil, err
	}

	var creationDate int64

	if args.CreationDate.Valid {
		creationDate = args.CreationDate.Time.Unix()
	}

	remove := args.Remove.Unix()
	createdInt := created.Unix()

	id, err := createRow(tx, createThing,
		args.CreatorID,
		args.Address,
		args.Type,
		createdInt,
		args.Description,
		args.Reason,
		remove,
		args.License,
		args.Version,
		args.Name,
		args.URL,
		args.DownloadMethod,
		args.RequestSource,
		creationDate,
	)
	if err != nil {
		errRollback := tx.Rollback()

		return nil, errors.Join(err, errRollback)
	}

	_, err = tx.Exec(createSubscription, args.CreatorID, id)
	if err != nil {
		errRollback := tx.Rollback()

		return nil, errors.Join(err, errRollback)
	}

	err = tx.Commit()
	if err != nil {
		return nil, err
	}

	return &database.Thing{
		ID:             id,
		CreatorID:      args.CreatorID,
		Address:        args.Address,
		Type:           args.Type,
		Created:        created,
		Description:    args.Description,
		Reason:         args.Reason,
		Remove:         args.Remove,
		License:        args.License,
		Version:        args.Version,
		Name:           args.Name,
		URL:            args.URL,
		DownloadMethod: args.DownloadMethod,
		RequestSource:  args.RequestSource,
		CreationDate:   args.CreationDate,
	}, nil
}

const getThings = `
SELECT things.id,creator_id, address, type, created, description, reason, remove, warned1, warned2, ` +
	`removed, license, version, things.name, url, download_method, request_source, creation_date,
CASE WHEN subscribers.thing_id IS NOT NULL THEN TRUE ELSE FALSE END AS subscribed,
CASE WHEN (things.creator_id = users.id) THEN TRUE ELSE FALSE END AS owner,
COALESCE(owner.name, '') AS owner_name
FROM things
LEFT JOIN users AS owner ON (owner.id = creator_id)
LEFT JOIN users ON (users.name = ?)
LEFT JOIN subscribers ON (things.id = subscribers.thing_id AND subscribers.user_id = users.id)
`

// GetThings returns things that match the given parameters. Also in the result
// is the last page that would return things if Page and ThingsPerPage are > 0.
func (m *DB) GetThings(params database.GetThingsParams) (*database.GetThingsResult, error) {
	rows, err := m.runGetThingsQuery(params)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var things []database.Thing

	for rows.Next() {
		thing, errc := getThingRowScan(rows)
		if errc != nil {
			return nil, errc
		}

		things = append(things, *thing)
	}

	if err = rows.Close(); err != nil {
		return nil, err
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	// lastPage, errc := m.calculateLastPage(params)
	// if errc != nil {
	// 	return nil, errc
	// }

	return &database.GetThingsResult{
		Things: things,
		// LastPage: lastPage,
	}, nil
}

const getThingByID = `
SELECT things.id,creator_id, address, type, created, description, reason, remove, warned1, warned2, 
	removed, license, version, things.name, url, download_method, request_source, creation_date,
	FALSE as subscribed,  FALSE as owner,
	COALESCE(owner.name, '') AS owner_name
FROM things
LEFT JOIN users AS owner ON (owner.id = creator_id)
WHERE things.id = ?
`

// GetThingByID returns a Thing with the given Thing ID.
func (m *DB) GetThingByID(id uint32) (*database.Thing, error) {
	rows, err := m.pool.Query(getThingByID, id)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	if gotRow := rows.Next(); !gotRow {
		return nil, ErrNoThing
	}

	thing, err := getThingRowScan(rows)
	if err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return thing, nil
}

const subscribeWithUsername = `INSERT INTO subscribers (user_id, thing_id)
SELECT users.id, things.id
FROM users
JOIN things ON things.id = ?
WHERE users.name = ?`

// PostSubscription records that a user is subscribed to a thing by adding a
// new row to the subscribers table given the users username and the ID of the
// thing they would like to subscribe to.
func (m *DB) PostSubscription(username string, thingID uint32) error {
	result, err := m.pool.Exec(subscribeWithUsername, thingID, username)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrInvalidSubscription
	}

	return nil
}

const unsubscribeWithUsername = `DELETE subscribers
FROM subscribers
JOIN users ON users.id = subscribers.user_id
JOIN things ON things.id = subscribers.thing_id
WHERE things.id = ? AND users.name = ? AND (users.id != things.creator_id);`

// DeleteSubscription removes a users subscription to a thing. The row is removed
// in the subscribers table given the users username and the ID of the thing they
// would like to unsubscribe to.
func (m *DB) DeleteSubscription(username string, thingID uint32) error {
	result, err := m.pool.Exec(unsubscribeWithUsername, thingID, username)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrInvalidSubscription
	}

	return nil
}

func getThingRowScan(rows *sql.Rows) (*database.Thing, error) { //nolint:funlen
	var thing database.Thing

	var created, remove, creationDate int64

	var warned1, warned2 sql.NullInt64

	if err := rows.Scan(
		&thing.ID,
		&thing.CreatorID,
		&thing.Address,
		&thing.Type,
		&created,
		&thing.Description,
		&thing.Reason,
		&remove,
		&warned1,
		&warned2,
		&thing.Removed,
		&thing.License,
		&thing.Version,
		&thing.Name,
		&thing.URL,
		&thing.DownloadMethod,
		&thing.RequestSource,
		&creationDate,
		&thing.Subscribed,
		&thing.Owner,
		&thing.CreatorName,
	); err != nil {
		return nil, err
	}

	thing.Remove = time.Unix(remove, 0).In(time.UTC)
	thing.Created = time.Unix(created, 0).In(time.UTC)

	assignNullTime(creationDate, &thing.CreationDate)

	if warned1.Valid {
		assignNullTime(warned1.Int64, &thing.Warned1)
	}

	if warned2.Valid {
		assignNullTime(warned2.Int64, &thing.Warned2)
	}

	return &thing, nil
}

func assignNullTime(number int64, date *null.Time) {
	if number != 0 {
		date.Time = time.Unix(number, 0).In(time.UTC)
		date.Valid = true
	}
}

func (m *DB) runGetThingsQuery(params database.GetThingsParams) (*sql.Rows, error) {
	var sql strings.Builder

	var vars []any //nolint:prealloc

	vars = append(vars, params.Username)

	sql.WriteString(getThings)

	getThingsParamsToSQL(params, &sql, &vars)

	rows, err := m.pool.Query(sql.String(), vars...)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

func getThingsParamsToSQL(params database.GetThingsParams, sql *strings.Builder, vars *[]any) {
	whereSQL(params, sql, vars)
	sql.WriteString("\nORDER BY remove ASC")
}

func whereSQL(params database.GetThingsParams, sql *strings.Builder, vars *[]any) {
	whereStarted := false

	if params.FilterOnType != database.ThingsTypeNil {
		sql.WriteString("\nWHERE type = ?")

		*vars = append(*vars, params.FilterOnType)
		whereStarted = true
	}

	if params.OnlySubscribed {
		onlySubscribedFilter(sql, whereStarted)
	}
}

func onlySubscribedFilter(sql *strings.Builder, whereStarted bool) {
	if whereStarted {
		sql.WriteString(" AND")
	} else {
		sql.WriteString("\nWHERE")
	}

	sql.WriteString(" subscribers.thing_id IS NOT NULL")
}

// func orderSQL(params database.GetThingsParams, sql *strings.Builder) {
// 	sql.WriteString("\nORDER BY ")

// 	// if params.OrderBy == "" {
// 	sql.WriteString(string("remove"))
// 	// } else {
// 	// 	sql.WriteString(string(params.OrderBy))
// 	// }

// 	sql.WriteString(" ")

// 	// if params.OrderDirection == "" {
// 	sql.WriteString(string("ASC"))
// 	// } else {
// 	// 	sql.WriteString(string(params.OrderDirection))
// 	// }
// }

// func limitSQL(params database.GetThingsParams, sql *strings.Builder) {
// 	if params.Page < 1 || params.ThingsPerPage < 1 {
// 		return
// 	}

// 	limit := strconv.Itoa(params.ThingsPerPage)
// 	offset := strconv.Itoa((params.Page - 1) * params.ThingsPerPage)

// 	sql.WriteString("\nLIMIT ")
// 	sql.WriteString(limit)
// 	sql.WriteString(" OFFSET ")
// 	sql.WriteString(offset)
// }

// const countThings = `SELECT COUNT(1) FROM things`
// const countThingsByUsernameSubscribed = countThings + `
// INNER JOIN subscribers ON subscribers.thing_id = things.id
// INNER JOIN users ON users.id = subscribers.user_id AND users.name = ?`

// func (m *DB) calculateLastPage(params database.GetThingsParams) (int, error) {
// 	// if params.Page < 1 || params.ThingsPerPage < 1 {
// 	// 	return 0, nil
// 	// }

// 	var (
// 		sql   strings.Builder
// 		count int64
// 		vars  []any
// 	)

// 	if params.OnlySubscribed {
// 		sql.WriteString(countThingsByUsernameSubscribed)

// 		vars = append(vars, params.Username)
// 	} else {
// 		sql.WriteString(countThings)
// 	}

// 	whereSQL(params, &sql, &vars)

// 	row := m.pool.QueryRow(sql.String(), vars...)

// 	if err := row.Scan(&count); err != nil {
// 		return 0, err
// 	}

// 	return int(math.Ceil(float64(count) / float64(params.ThingsPerPage))), nil
// }

const deleteUser = `DELETE FROM users WHERE id = ?`

// DeleteUser deletes the user with the given ID. This will also delete any
// subscriptions the user had (but not any Things the user created).
func (m *DB) DeleteUser(id uint32) error {
	_, err := m.pool.Exec(deleteUser, id)

	return err
}

const deleteThing = `DELETE FROM things WHERE id = ?`

// DeleteThing deletes the thing with the given ID.
func (m *DB) DeleteThing(id uint32) error {
	_, err := m.pool.Exec(deleteThing, id)

	return err
}

const softDelete = `UPDATE  things  SET removed = 1  WHERE id = ?` //nolint:unused

const extendRemoval = `UPDATE things SET remove = ?, warned1 = NULL, warned2 = NULL WHERE id = ?;` //nolint:unused

const updateDescription = `UPDATE things SET description = ? WHERE id = ?;` //nolint:unused

const firstWarningSent = `UPDATE things SET warned1 = ? WHERE id = ?;` //nolint:unused

const secondWarningSent = `UPDATE things SET warned2 = ? WHERE id = ?;` //nolint:unused
