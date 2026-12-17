/*******************************************************************************
* Copyright (c) 2026 Genome Research Ltd.
*
* Authors:
*	- Sendu Bala <sb10@sanger.ac.uk>
*   - Amber Faruque <af35@sanger.ac.uk>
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

package server

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-resty/resty/v2"
	gas "github.com/wtsi-hgi/go-authserver"
	"github.com/wtsi-hgi/tt/database"
)

const (
	ErrInvalidInput     = Error("Invalid input")
	ErrInternal         = Error("internal error")
	serverTokenBasename = ".tt.token"
	ErrBadOrderBy       = Error("Order by is invalid")
)

type OrderBy string

const (
	OrderByAddress OrderBy = "address"
	OrderByType    OrderBy = "type"
	OrderByReason  OrderBy = "reason"
	OrderByRemove  OrderBy = "remove"
)

func newOrderBy(str string) (OrderBy, error) {
	var orderBy OrderBy

	switch OrderBy(str) {
	case OrderByAddress:
		orderBy = OrderByAddress
	case OrderByType:
		orderBy = OrderByType
	case OrderByReason:
		orderBy = OrderByReason
	case "", OrderByRemove:
		orderBy = OrderByRemove
	default:
		return "", ErrBadOrderBy
	}

	return orderBy, nil
}

type clientOpts struct {
	orderByColumn OrderBy
	sortDirection int
	filter        database.GetThingsParams
}

type ClientOpt func(*clientOpts) error

// ClientSortBy is used to set an optional sorting filter that can
// be used when calling the client get method.
func ClientSortBy(column string) ClientOpt {
	return func(co *clientOpts) error {
		orderBy, err := newOrderBy(column)
		co.orderByColumn = orderBy

		return err
	}
}

// ClientSortDir is used to specify an optional sorting direction filter that can
// be used when calling the client GetThings method.
func ClientOrderDir(dir int) ClientOpt {
	return func(co *clientOpts) error {
		co.sortDirection = max(min(dir, 1), -1)

		return nil
	}
}

// ClientFilterByType is used to set an optional sorting filter that can
// be used when calling the client GetThings method.
func ClientFilterByType(filterOnType database.ThingsType) ClientOpt {
	return func(co *clientOpts) error {
		co.filter.FilterOnType = filterOnType

		return nil
	}
}

// ClientUsername is used to set the username of the user who is retrieving the
// data when calling the client GetThings method.
func ClientUsername(username string) ClientOpt {
	return func(co *clientOpts) error {
		co.filter.Username = username

		return nil
	}
}

// ClientOnlySub is used to set the boolean to indicate that only Things the user
// is subscribed to are desired to be retrieved when calling the client GetThings method.
func ClientOnlySub() ClientOpt {
	return func(co *clientOpts) error {
		co.filter.OnlySubscribed = true

		return nil
	}
}

// Client is used to interact with the Server over the network, with
// authentication.
type Client struct {
	url  string
	cert string
	jwt  string
}

// ThingWithSubscriberDetails contains a Thing, the user who created it and a list of
// the database users who are subscribed to it.
type ThingWithSubscriberDetails struct {
	database.Thing
	Subscribers []database.User
	Creator     database.User
}

// NewClient returns a Client you can use to call methods on a Server listening
// at the given domain:port url.
//
// Provide a non-blank path to a certificate to force us to trust that
// certificate, eg. if the server was started with a self-signed certificate.
//
// Optionally provide a username and password in order to login.
// This will check the user has the correct authority in a JWT.
func NewClient(url, cert string) (*Client, error) {
	c, err := gas.NewClientCLI(".tt.jwt", serverTokenBasename, url, cert, false)
	if err != nil {
		return nil, err
	}

	jwt, err := c.GetJWT()
	if err != nil {
		return nil, err
	}

	return &Client{
		url:  url,
		cert: cert,
		jwt:  jwt,
	}, nil
}

func (c *Client) request() *resty.Request {
	return gas.NewAuthenticatedClientRequest(c.url, c.cert, c.jwt)
}

// CreateUser adds the given user to the database.
func (c *Client) CreateUser(u *database.User) error {
	resp, err := c.request().ForceContentType("application/json").SetBody(u).Post(EndPointAuthUser)
	if err != nil {
		return err
	}

	if resp.StatusCode() != http.StatusNoContent {
		return errors.New(resp.String()) //nolint:err113
	}

	return nil
}

// GetUser checks that a user exists in the database.
func (c *Client) GetUserByName(username string) (*database.User, error) {
	user := &database.User{}

	resp, err := c.request().SetHeader("Accept", "application/json").SetQueryParam("name", username).
		SetResult(user).
		Get(EndPointAuthUser)
	if err != nil {
		return nil, err
	}

	return user, responseToErr(resp)
}

// responseToErr converts a response's status code to one of our errors, or nil
// if there's no problem.
func responseToErr(resp *resty.Response) error {
	var err error

	switch resp.StatusCode() {
	case http.StatusUnauthorized:
		err = gas.ErrNoAuth
	case http.StatusBadRequest:
		err = ErrInvalidInput
	case http.StatusNotFound:
		err = gas.ErrNeedsAuth
	case http.StatusOK:
		return nil
	default:
		err = ErrInternal
	}

	body := string(resp.Body())

	if body != "" {
		err = fmt.Errorf("%w: %s", err, body)
	}

	return err
}

// PostThing posts a thing to the database.
func (c *Client) PostThing(t *database.CreateThingParams) error {
	resp, err := c.request().ForceContentType("application/json").SetBody(t).Post(EndPointAuthThings)
	if err != nil {
		return err
	}

	if resp.StatusCode() != http.StatusNoContent {
		return errors.New(resp.String()) //nolint:err113
	}

	return nil
}

// GetSubscribers gets the subscribers to a thing given the Thing ID.
func (c *Client) GetSubscribers(thingID uint32) ([]database.Subscriber, error) {
	subscribers := []database.Subscriber{}

	resp, err := c.request().SetHeader("Accept", "application/json").
		SetResult(&subscribers).
		Get(fmt.Sprintf("%s/%d", EndPointAuthSubscriber, thingID))
	if err != nil {
		return nil, err
	}

	if resp.StatusCode() != http.StatusOK {
		return nil, errors.New(resp.String()) //nolint:err113
	}

	return subscribers, responseToErr(resp)
}

// Subscribe registers a users subscription given their username and the ID of the thing that they would like
// to subscribe to.
func (c *Client) Subscribe(subscription *database.NewSubscriptionParams) error {
	resp, err := c.request().SetHeader("Accept", "application/json").ForceContentType("application/json").
		SetBody(subscription).Post(EndPointAuthSubscriber)
	if err != nil {
		return err
	}

	if resp.StatusCode() != http.StatusNoContent {
		return errors.New(resp.String()) //nolint:err113
	}

	return nil
}

// Unsubscribe removes a users subscription given their username and the ID of the thing that they would like
// to unsubscribe to.
func (c *Client) Unsubscribe(subscription *database.NewSubscriptionParams) error {
	//
	resp, err := c.request().SetHeader("Accept", "application/json").ForceContentType("application/json").
		SetBody(subscription).Delete(EndPointAuthSubscriber)
	if err != nil {
		return err
	}

	if resp.StatusCode() != http.StatusNoContent {
		return errors.New(resp.String()) //nolint:err113
	}

	return nil
}

// GetUserByID gets a user given the user ID.
func (c *Client) GetUserByID(id uint32) (*database.User, error) {
	user := &database.User{}

	resp, err := c.request().SetHeader("Accept", "application/json").
		SetQueryParam("id", strconv.Itoa(int(id))).
		SetResult(&user).
		Get(EndPointAuthUser)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode() != http.StatusOK {
		return nil, errors.New(resp.String()) //nolint:err113
	}

	return user, responseToErr(resp)
}

// GetThings retrieves Things from the database. This can be optionally filtered or ordered using the
// ClientOpts methods.
func (c *Client) GetThings(opts ...ClientOpt) ([]database.Thing, error) {
	co := clientOpts{sortDirection: 1}

	things := []database.Thing{}

	for _, opt := range opts {
		if err := opt(&co); err != nil {
			return nil, err
		}
	}

	resp, err := c.request().SetHeader("Accept", "application/json").SetQueryParams(map[string]string{
		"type":       string(co.filter.FilterOnType),
		"username":   co.filter.Username,
		"subscribed": strconv.FormatBool(co.filter.OnlySubscribed),
	}).
		SetResult(&things).
		Get(EndPointAuthThings)
	if err != nil {
		return nil, err
	}

	things = sortThings(things, co)

	return things, responseToErr(resp)
}

func sortThings(things []database.Thing, co clientOpts) []database.Thing {
	slices.SortFunc(things, func(a, b database.Thing) int {
		switch co.orderByColumn {
		case OrderByAddress:
			return strings.Compare(a.Address, b.Address)
		case OrderByType:
			return strings.Compare(string(a.Type), string(b.Type))
		case OrderByReason:
			return strings.Compare(a.Reason, b.Reason)
		case OrderByRemove:
			return a.Remove.Compare(b.Remove)
		}

		return 0
	})

	if co.sortDirection == -1 {
		slices.Reverse(things)
	}

	return things
}

// GetThingByID returns a thing given an ID.
func (c *Client) GetThingByID(id uint32) (*database.Thing, error) {
	thing := &database.Thing{}

	resp, err := c.request().SetHeader("Accept", "application/json").
		SetResult(&thing).
		Get(fmt.Sprintf("%s/%d", EndPointAuthThings, id))
	if err != nil {
		return nil, err
	}

	return thing, responseToErr(resp)
}

// GetThingAndSubscriberDetails returns a struct with a Thing and
// information about its subscribers given.
func (c *Client) GetThingAndSubscriberDetails(tID uint32) (*ThingWithSubscriberDetails, error) {
	thing, err := c.GetThingByID(tID)
	if err != nil {
		return nil, err
	}

	subs, err := c.GetSubscribers(tID)
	if err != nil {
		return nil, err
	}

	userSubs := []database.User{}

	for _, sub := range subs {
		user, errc := c.GetUserByID(sub.UserID)
		if errc != nil {
			return nil, errc
		}

		userSubs = append(userSubs, *user)
	}

	creator, errc := c.GetUserByID(thing.CreatorID)
	if errc != nil {
		return nil, errc
	}

	return &ThingWithSubscriberDetails{Thing: *thing, Subscribers: userSubs, Creator: *creator}, err
}
