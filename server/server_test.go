/*******************************************************************************
 * Copyright (c) 2026 Genome Research Ltd.
 *
 * Authors:
 *	 - Sendu Bala <sb10@sanger.ac.uk>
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
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	sqle "github.com/dolthub/go-mysql-server"
	"github.com/dolthub/go-mysql-server/memory"
	"github.com/dolthub/go-mysql-server/server"
	"github.com/dolthub/go-mysql-server/sql"
	"github.com/dolthub/go-mysql-server/sql/analyzer"
	"github.com/gin-gonic/gin"
	gsdmysql "github.com/go-sql-driver/mysql"
	"github.com/sirupsen/logrus"
	. "github.com/smartystreets/goconvey/convey"
	gas "github.com/wtsi-hgi/go-authserver"
	"github.com/wtsi-hgi/graceful"
	"github.com/wtsi-hgi/tt/database"
	"github.com/wtsi-hgi/tt/database/mysql"
	"github.com/wtsi-hgi/tt/internal"
)

const (
	ErrInvalidUserID       = database.Error("No User found with that ID")
	defaultTestEmailDomain = "@default.domain"
)

func init() { //nolint:gochecknoinits
	logrus.SetOutput(io.Discard)
}

func newTestDB(t *testing.T) *mysql.DB {
	t.Helper()

	// Set up sql test server.
	dbName := "db"
	db := memory.NewDatabase(dbName)
	db.EnablePrimaryKeyIndexes()
	pro := memory.NewDBProvider(db)

	engine := sqle.New(analyzer.NewDefault(pro),
		&sqle.Config{TemporaryUsers: []sqle.TemporaryUser{{Username: "User", Password: "Password"}}})

	config := server.Config{
		Protocol: "tcp",
		Address:  "127.0.0.1:0",
	}
	s, err := server.NewServer(config, engine, sql.NewContext, memory.NewSessionBuilder(pro), nil)
	So(err, ShouldBeNil)

	go s.Start() //nolint:errcheck

	database, err := mysql.New(&gsdmysql.Config{
		User:                 "User",
		Passwd:               "Password",
		Net:                  "tcp",
		Addr:                 s.Listener.Addr().String(),
		AllowNativePasswords: true,
		DBName:               dbName,
	})
	So(err, ShouldBeNil)

	return database
}

func TestServer(t *testing.T) {
	serverCert, serverKey, err := gas.CreateTestCert(t)

	Convey("Given a valid Config", t, func() {
		So(err, ShouldBeNil)

		logWriter := gas.NewStringLogger()
		mdb := newTestDB(t)
		So(mdb.Reset(), ShouldBeNil)

		conf := Config{
			HTTPLogger:         logWriter,
			Database:           mdb,
			DefaultEmailDomain: defaultTestEmailDomain,
			AuthCallback:       func(username, password string) (bool, string) { return true, "1" },
			Key:                serverKey,
			Cert:               serverCert,
			TokenFileName:      serverTokenBasename,
		}
		So(conf.CheckValid(), ShouldBeNil)

		s, err := New(conf)
		So(err, ShouldBeNil)

		us := (*struct {
			_          *gin.Engine
			_          *graceful.Server
			_          sync.Mutex
			_          *gin.RouterGroup
			serverUser string
		})(unsafe.Pointer(&s.Server))
		w := httptest.NewRecorder()
		user, err := user.Current()
		So(err, ShouldBeNil)

		r, err := http.NewRequest(http.MethodPost, gas.EndPointJWT,
			strings.NewReader("username="+user.Username+"&password=123"))
		So(err, ShouldBeNil)

		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		s.Router().ServeHTTP(w, r)

		var jwt string

		So(json.Unmarshal(w.Body.Bytes(), &jwt), ShouldBeNil)

		Convey("You can start and stop the server", func() {
			errCh := make(chan error, 1)

			go func() {
				errCh <- s.Start(":0", "", "")
			}()

			<-time.After(1 * time.Second)

			s.Stop()

			err = <-errCh
			So(err, ShouldBeNil)
		})

		Convey("You can use the root endpoint", func() {
			recorder := recordRequest(s, "GET", pageRootPath, "", jwt)
			So(recorder.Code, ShouldEqual, http.StatusOK)
			So(recorder.Header().Get("Content-Type"), ShouldEqual, "text/html; charset=utf-8")
			actual := recorder.Body.String()
			So(actual, ShouldContainSubstring, "<title>")
		})

		Convey("You can POST to the user endpoint and GET from it", func() {
			count, err := mdb.CountTableRows("users")
			So(err, ShouldBeNil)
			So(count, ShouldEqual, 0)

			user := internal.GetExampleUser(1)
			thingJSON, err := json.Marshal(user)
			So(err, ShouldBeNil)

			code := testEndpointCode(s, "POST", EndPointAuthUser, string(thingJSON), jwt)
			So(code, ShouldEqual, http.StatusNoContent)

			count, err = mdb.CountTableRows("users")
			So(err, ShouldBeNil)
			So(count, ShouldEqual, 1)

			code = testEndpointCode(s, "GET", EndPointAuthUser+"?name=user1", "", jwt)
			So(code, ShouldEqual, http.StatusOK)

			code = testEndpointCode(s, "GET", EndPointAuthUser+"?id=1", "", jwt)
			So(code, ShouldEqual, http.StatusOK)

			code = testEndpointCode(s, "GET", EndPointAuthUser+"?name=nobody", "", jwt)
			So(code, ShouldEqual, http.StatusInternalServerError)

			code = testEndpointCode(s, "GET", EndPointAuthUser+"?id=0", "", jwt)
			So(code, ShouldEqual, http.StatusInternalServerError)

			Convey("You can POST thing details to the things endpoint and listen for SSE updates", func() {
				// Set up listener.
				l, err := net.Listen("tcp", "127.0.0.1:0")
				So(err, ShouldBeNil)

				l.Close()

				addr, stopServerFunc, err := gas.StartTestServer(s, serverCert, serverKey)
				So(err, ShouldBeNil)

				Reset(func() { stopServerFunc() }) //nolint: errcheck

				ch, err := gas.SSERead("https://"+addr+EndPointAuthSseThingsEventName, serverCert)
				So(err, ShouldBeNil)

				ch2, err := gas.SSERead("https://"+addr+EndPointAuthSseThingsEventName, serverCert)
				So(err, ShouldBeNil)

				// Post a thing.
				numRows, err := mdb.CountTableRows("things")
				So(err, ShouldBeNil)
				So(numRows, ShouldEqual, 0)

				newUser, thing, _ := internal.GetExampleResourceData()
				thingParams := thing.ToCreateParams(newUser)

				thingJSON, err = json.Marshal(thingParams)
				So(err, ShouldBeNil)

				code := testEndpointCode(s, "POST", EndPointAuthThings, string(thingJSON), jwt)
				So(code, ShouldEqual, http.StatusNoContent)

				numRows, err = mdb.CountTableRows("things")
				So(err, ShouldBeNil)
				So(numRows, ShouldEqual, 1)

				// Test invalid post.
				code = testEndpointCode(s, "POST", EndPointAuthThings, "", jwt)
				So(code, ShouldEqual, http.StatusBadRequest)

				numRowsAfter, err := mdb.CountTableRows("things")
				So(err, ShouldBeNil)
				So(numRows, ShouldEqual, numRowsAfter)

				code = testEndpointCode(s, "GET", EndPointAuthThings+"/1", "", jwt)
				So(code, ShouldEqual, http.StatusOK)

				// Test invalid get.
				code = testEndpointCode(s, "GET", EndPointAuthThings+"/0", "", jwt)
				So(code, ShouldEqual, http.StatusInternalServerError)
				// Listen to channels.
				info := <-ch
				info2 := <-ch2

				So(info, ShouldContainSubstring, "{\"ID\":1,\"CreatorID\":1,\"Address\":\"address\",")
				So(info, ShouldEqual, info2)

				Convey("You are a subscriber to the thing you created", func() {
					count, err = mdb.CountTableRows("users")
					So(err, ShouldBeNil)
					So(count, ShouldEqual, 1)

					count, err = mdb.CountTableRows("subscribers")
					So(err, ShouldBeNil)
					So(count, ShouldEqual, 1)
				})

				Convey("You can POST, GET and DELETE your subscriptions", func() {
					// Create a second user.
					user := database.User{Name: "username", Email: "username@something"}

					thingJSON, errc := json.Marshal(user)
					So(errc, ShouldBeNil)

					code := testEndpointCode(s, "POST", EndPointAuthUser, string(thingJSON), jwt) //nolint: govet
					So(code, ShouldEqual, http.StatusNoContent)

					count, errc = mdb.CountTableRows("users")
					So(errc, ShouldBeNil)
					So(count, ShouldEqual, 2)

					// Post sub.
					subParams := database.NewSubscriptionParams{Username: user.Name, ThingID: 1}
					thingJSON, errc = json.Marshal(subParams)
					So(errc, ShouldBeNil)

					code = testEndpointCode(s, "POST", EndPointAuthSubscriber, string(thingJSON), jwt)
					So(code, ShouldEqual, http.StatusNoContent)

					target := EndPointAuthSubscriber + "?username=" + user.Name

					code = testEndpointCode(s, "GET", target, "", jwt)
					So(code, ShouldEqual, http.StatusOK)

					count, errc = mdb.CountTableRows("subscribers")
					So(errc, ShouldBeNil)
					So(count, ShouldEqual, 2)
					// Delete sub.
					code = testEndpointCode(s, "DELETE", EndPointAuthSubscriber, string(thingJSON), jwt)
					So(code, ShouldEqual, http.StatusNoContent)

					target = EndPointAuthSubscriber + "?username=" + user.Name
					code = testEndpointCode(s, "GET", target, "", jwt)
					So(code, ShouldEqual, http.StatusOK)

					count, errc = mdb.CountTableRows("subscribers")
					So(errc, ShouldBeNil)
					So(count, ShouldEqual, 1)
				})

				Convey("You can DELETE Things", func() {
					target := EndPointAuthThings + "/" + strconv.Itoa(int(1))
					code = testEndpointCode(s, "DELETE", target, "", jwt)
					So(code, ShouldEqual, http.StatusOK)

					count, err = mdb.CountTableRows("things")
					So(err, ShouldBeNil)
					So(count, ShouldEqual, 0)
				})

				Convey("You can't POST to the things endpoint without providing complete thing details", func() {
					countBefore, err := mdb.CountTableRows("things")
					So(err, ShouldBeNil)

					code := testEndpointCode(s, "POST", EndPointAuthThings, "", jwt)
					So(code, ShouldEqual, http.StatusBadRequest)

					countAfter, err := mdb.CountTableRows("things")
					So(err, ShouldBeNil)
					So(countBefore, ShouldEqual, countAfter)
				})
			})

			Convey("You can not POST another user to the user endpoint if you are not an admin", func() {
				us.serverUser = "Admin"
				user := internal.GetExampleUser(2)
				thingJSON, err := json.Marshal(user)
				So(err, ShouldBeNil)

				countBefore, err := mdb.CountTableRows("users")
				So(err, ShouldBeNil)

				code := testEndpointCode(s, "POST", EndPointAuthUser, string(thingJSON), jwt)
				So(code, ShouldEqual, http.StatusUnauthorized)

				countAfter, err := mdb.CountTableRows("users")
				So(err, ShouldBeNil)
				So(countBefore, ShouldEqual, countAfter)

				Convey("You can not POST to the things endpoint if you are not an admin", func() {
					newUser, thing, _ := internal.GetExampleResourceData()
					thingParams := thing.ToCreateParams(newUser)

					thingJSON, err = json.Marshal(thingParams)
					So(err, ShouldBeNil)

					code := testEndpointCode(s, "POST", EndPointAuthThings, string(thingJSON), jwt)
					So(code, ShouldEqual, http.StatusUnauthorized)

					count, err = mdb.CountTableRows("things")
					So(err, ShouldBeNil)
					So(count, ShouldEqual, 0)
				})
			})
		})

		Convey("You can POST yourself as a user to the user endpoint as a non Admin", func() {
			us.serverUser = "Admin"
			currentUser := user
			user := &database.User{
				ID:    1,
				Name:  currentUser.Username,
				Email: currentUser.Username + conf.DefaultEmailDomain,
			}
			thingJSON, err := json.Marshal(user)
			So(err, ShouldBeNil)

			code := testEndpointCode(s, "POST", EndPointAuthUser, string(thingJSON), jwt)
			So(code, ShouldEqual, http.StatusNoContent)

			count, err := mdb.CountTableRows("users")
			So(err, ShouldBeNil)
			So(count, ShouldEqual, 1)

			u, err := s.db.GetUserByID(1)
			So(err, ShouldBeNil)

			So(u, ShouldResemble, user)

			Convey("You can POST your things to the thing endpoint ", func() {
				thingPostAndSubTests(mdb, s, jwt, user)
			})
		})

		Convey("You can not post things without a valid authentication method", func() {
			code := testEndpointCode(s, "POST", EndPointAuthThings, "", 0)
			So(code, ShouldEqual, http.StatusUnauthorized)

			count, err := mdb.CountTableRows("things")
			So(err, ShouldBeNil)
			So(count, ShouldEqual, 0)
		})

		Convey("You can GET the things endpoint and filter ", func() {
			// Post example data.
			actual := testEndpoint(s, "GET", EndPointAuthThings, jwt)
			So(strings.Count(actual, "\"ID\":"), ShouldEqual, 0)

			internalUsers, internalThings, _ := internal.GetExampleData()
			for i, thing := range internalThings {
				thing.CreatorID = internalUsers[0].ID
				thingParams := thing.ToCreateParams(internalUsers[0])

				thingJSON, err := json.Marshal(thingParams)
				So(err, ShouldBeNil)

				code := testEndpointCode(s, "POST", EndPointAuthThings, string(thingJSON), jwt)
				So(code, ShouldEqual, http.StatusNoContent)

				numRows, err := mdb.CountTableRows("things")
				So(err, ShouldBeNil)
				So(numRows, ShouldEqual, i+1)
			}

			actual = testEndpoint(s, "GET", EndPointAuthThings, jwt)

			So(strings.Count(actual, "\"ID\":"), ShouldEqual, 10)

			// actual = testEndpoint(s, "GET", EndPointAuthThings+"?dir=DESC", jwt)
			// So(strings.Count(actual, "\"ID\":"), ShouldEqual, 10)

			// code := testEndpointCode(s, "GET", EndPointAuthThings+"?dir=BAD", "", jwt)
			// So(code, ShouldEqual, http.StatusBadRequest)

			// code = testEndpointCode(s, "GET", EndPointAuthThings+"?sort=bad", "", jwt)
			// So(code, ShouldEqual, http.StatusBadRequest)

			actual = testEndpoint(s, "GET", EndPointAuthThings+"?type=s3", jwt)
			So(strings.Count(actual, "\"ID\":"), ShouldEqual, 2)

			So(actual, ShouldContainSubstring, "CreatorID")

			// code = testEndpointCode(s, "GET", EndPointAuthThings+"?type=bad", "", jwt)
			// So(code, ShouldEqual, http.StatusBadRequest)

			// actual = testEndpoint(s, "GET", EndPointAuthThings+"?page=1&per_page=3", jwt)
			// So(strings.Count(actual, "\"ID\":"), ShouldEqual, 3)

			// actual = testEndpoint(s, "GET", EndPointAuthThings+"?page=2&per_page=3", jwt)
			// So(strings.Count(actual, "\"ID\":"), ShouldEqual, 3)
		})
	})
}

func TestWebServerWithCookie(t *testing.T) {
	serverCert, serverKey, err := gas.CreateTestCert(t)

	Convey("Given a valid Config", t, func() {
		So(err, ShouldBeNil)

		logWriter := gas.NewStringLogger()
		mdb := newTestDB(t)
		So(mdb.Reset(), ShouldBeNil)

		conf := Config{
			HTTPLogger:         logWriter,
			Database:           mdb,
			DefaultEmailDomain: defaultTestEmailDomain,
			Key:                serverKey,
			Cert:               serverCert,
			TokenFileName:      serverTokenBasename,
			AuthCallback:       func(username, password string) (bool, string) { return true, "1" },
			CookieName:         "nginxauth",
		}

		s, err := New(conf)
		So(err, ShouldBeNil)

		user := "any"
		cookie := &http.Cookie{ //nolint:gosec
			Name:  "nginxauth",
			Value: base64.StdEncoding.EncodeToString([]byte(user + ":")),
		}

		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(
			http.MethodGet,
			EndPointAuthThings,
			nil,
		)
		request.AddCookie(cookie)
		s.Router().ServeHTTP(recorder, request)
		So(recorder.Code, ShouldEqual, http.StatusOK)

		Convey("You can start and stop the server", func() {
			errCh := make(chan error, 1)

			go func() {
				errCh <- s.Start(":0", "", "")
			}()

			<-time.After(1 * time.Second)

			s.Stop()

			err = <-errCh
			So(err, ShouldBeNil)
		})

		Convey("You can GET the things endpoint", func() {
			_, internalThings, _ := internal.GetExampleData()
			for i, thing := range internalThings {
				thing.CreatorID = 1
				internalThings[i].CreatorID = 1
				internalThings[i].Owner = true
				thingParams := thing.ToCreateParams(&database.User{Name: user})

				thingJSON, err := json.Marshal(thingParams)
				So(err, ShouldBeNil)

				code := testEndpointCode(s, "POST", EndPointAuthThings, string(thingJSON), cookie)
				So(code, ShouldEqual, http.StatusNoContent)

				numRows, err := mdb.CountTableRows("things")
				So(err, ShouldBeNil)
				So(numRows, ShouldEqual, i+1)
			}

			actual := testEndpoint(s, "GET", EndPointAuthThings, cookie)
			So(strings.Count(actual, "\"ID\":"), ShouldEqual, 10)

			// actual = testEndpoint(s, "GET", EndPointAuthThings+"?dir=DESC", cookie)
			// So(strings.Count(actual, "\"ID\":"), ShouldEqual, 10)

			// code := testEndpointCode(s, "GET", EndPointAuthThings+"?dir=BAD", "", cookie)
			// So(code, ShouldEqual, http.StatusBadRequest)

			// code = testEndpointCode(s, "GET", EndPointAuthThings+"?sort=bad", "", cookie)
			// So(code, ShouldEqual, http.StatusBadRequest)

			Convey("You have been created as a user", func() {
				count, err := mdb.CountTableRows("users")
				So(err, ShouldBeNil)
				So(count, ShouldEqual, 1)

				code := testEndpointCode(s, "GET", EndPointAuthUser+"?name="+user, "", cookie)
				So(code, ShouldEqual, http.StatusOK)

				u, err := s.db.GetUserByName(user)
				So(err, ShouldBeNil)
				So(u, ShouldResemble, &database.User{ID: 1, Name: user, Email: user + s.DefaultEmailDomain})
			})
		})

		Convey("You can not POST other users to the user endpoint", func() {
			userPost := internal.GetExampleUser(2)
			thingJSON, err := json.Marshal(userPost)
			So(err, ShouldBeNil)

			countBefore, err := mdb.CountTableRows("users")
			So(err, ShouldBeNil)

			code := testEndpointCode(s, "POST", EndPointAuthUser, string(thingJSON), cookie)
			So(code, ShouldEqual, http.StatusUnauthorized)

			countAfter, err := mdb.CountTableRows("users")
			So(err, ShouldBeNil)
			So(countBefore, ShouldEqual, countAfter)

			userPost = &database.User{
				ID:    1,
				Name:  user,
				Email: user + conf.DefaultEmailDomain,
			}

			userInDB, err := s.db.GetUserByID(1)
			So(err, ShouldBeNil)
			So(userInDB, ShouldResemble, userPost)

			Convey("You can POST your things to the thing endpoint ", func() {
				thingPostAndSubTests(mdb, s, cookie, userPost)
			})
		})

		Convey("You can POST a thing to the thing endpoint without being a user yet", func() {
			count, err := mdb.CountTableRows("users")
			So(err, ShouldBeNil)
			So(count, ShouldEqual, 1)

			_, thing, _ := internal.GetExampleResourceData()
			thingParams := thing.ToCreateParams(&database.User{Name: user})

			thingJSON, err := json.Marshal(thingParams)
			So(err, ShouldBeNil)

			code := testEndpointCode(s, "POST", EndPointAuthThings, string(thingJSON), cookie)

			So(code, ShouldEqual, http.StatusNoContent)

			count, err = mdb.CountTableRows("things")
			So(err, ShouldBeNil)
			So(count, ShouldEqual, 1)

			things, err := s.db.GetThings(database.GetThingsParams{})
			things.Things[0].Created = time.Time{}
			thing.CreatorName = user

			So(err, ShouldBeNil)
			So(things.Things[0], ShouldResemble, thing)

			count, err = mdb.CountTableRows("users")
			So(err, ShouldBeNil)
			So(count, ShouldEqual, 1)

			Convey("You are a subscriber to the thing you created", func() {
				exampleSubscriber := database.Subscriber{
					UserID:  1,
					ThingID: thing.ID,
				}

				count, err = mdb.CountTableRows("subscribers")
				So(err, ShouldBeNil)
				subs, err := s.db.GetSubscribers(things.Things[0].ID)
				So(err, ShouldBeNil)

				So(subs[0], ShouldResemble, exampleSubscriber)
			})
		})
	})
}

func thingPostAndSubTests(mdb *mysql.DB, s *Server, auth any, user *database.User) {
	_, thing, _ := internal.GetExampleResourceData()
	thing.CreatorName = user.Name
	thingParams := thing.ToCreateParams(user)

	thingJSON, err := json.Marshal(thingParams)
	So(err, ShouldBeNil)

	code := testEndpointCode(s, "POST", EndPointAuthThings, string(thingJSON), auth)
	So(code, ShouldEqual, http.StatusNoContent)

	count, err := mdb.CountTableRows("things")
	So(err, ShouldBeNil)
	So(count, ShouldEqual, 1)

	t, err := s.db.GetThingByID(1)
	So(err, ShouldBeNil)

	t.Created = time.Time{}
	So(t, ShouldResemble, &thing)

	Convey("You are a subscriber to the thing you created", func() {
		count, err := mdb.CountTableRows("subscribers")
		So(err, ShouldBeNil)
		So(count, ShouldEqual, 1)
		So(t.ID, ShouldResemble, thing.ID)
		So(t.CreatorID, ShouldEqual, user.ID)
	})
}

func testEndpoint(s *Server, method, target string, auth any) string { //nolint:unparam
	recorder := recordRequest(s, method, target, "", auth)
	So(recorder.Code, ShouldEqual, http.StatusOK)
	So(recorder.Header().Get("Content-Type"), ShouldEqual, "application/json; charset=utf-8")

	return recorder.Body.String()
}

func recordRequest(s *Server, method, target, body string, auth any) *httptest.ResponseRecorder {
	var bodyReader io.Reader

	if body != "" {
		bodyReader = strings.NewReader(body)
	}

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, bodyReader)

	switch auth := auth.(type) {
	case *http.Cookie:
		req.AddCookie(auth)
	case string:
		req.Header.Set("Authorization", "Bearer "+auth)
	}

	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	s.Router().ServeHTTP(recorder, req)

	return recorder
}

func testEndpointCode(s *Server, method, target, body string, auth any) int {
	recorder := recordRequest(s, method, target, body, auth)

	return recorder.Code
}
