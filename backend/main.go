package main

import (
	"context"
	"database/sql"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/Pterapogon/aquagraph/backend/growth"
	"github.com/Pterapogon/aquagraph/backend/tank"
	"github.com/go-sql-driver/mysql"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)
	config := mysql.NewConfig()
	config.Net = "tcp"
	config.ClientFoundRows = true // Count matched rows even when an authenticated update changes no values.
	config.Addr = "mysql:3306"
	config.DBName = os.Getenv("MYSQL_DATABASE")
	config.User = os.Getenv("MYSQL_USER")
	config.Passwd = os.Getenv("MYSQL_PASSWORD")
	config.Timeout = 3 * time.Second
	config.ReadTimeout = 3 * time.Second
	config.WriteTimeout = 3 * time.Second
	connector, err := mysql.NewConnector(config)
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	if len(os.Args) == 2 && os.Args[1] == "maintenance" {
		if err := maintain(context.Background(), db); err != nil {
			log.Fatal(err)
		}
		return
	}
	go runDaily(db)
	registration := account.Registration{Accounts: accountStore{db: db}, HashPassword: hashPassword}
	protection := http.NewCrossOriginProtection()
	mux.Handle("POST /api/accounts", protection.Handler(registrationHandler(registration)))
	login := account.Login{Accounts: accountStore{db: db}, VerifyPassword: verifyPassword}
	mux.Handle("POST /api/sessions", protection.Handler(loginHandler(login)))
	logout := account.Logout{Sessions: accountStore{db: db}}
	mux.Handle("DELETE /api/sessions/current", protection.Handler(logoutHandler(logout)))
	avatar := avatarHandler(accountStore{db: db})
	mux.Handle("GET /api/profile/avatar", avatar)
	mux.Handle("PUT /api/profile/avatar", protection.Handler(avatar))
	profile := profileHandler(account.Profile{Accounts: accountStore{db: db}})
	mux.Handle("GET /api/profile/display-name", profile)
	mux.Handle("PUT /api/profile/display-name", protection.Handler(profile))
	tankRegistration := tank.Registration{Tanks: tankStore{db: db}}
	mux.Handle("POST /api/tanks", protection.Handler(tankRegistrationHandler(tankRegistration)))
	mux.Handle("GET /api/tanks", tankListHandler(tankStore{db: db}.ListOwned))
	mux.Handle("GET /api/tanks/public", tankListHandler(tankStore{db: db}.ListPublic))
	mux.Handle("GET /api/public/tanks/{tankId}", tankDetailHandler(tankStore{db: db}.FindPublic))
	mux.Handle("GET /api/public/tanks/{tankId}/components", tankComponentsHandler(tankStore{db: db}.ListPublicComponents))
	mux.Handle("GET /api/tanks/{tankId}", tankDetailHandler(tankStore{db: db}.FindOwned))
	mux.Handle("PUT /api/tanks/{tankId}", protection.Handler(tankEditHandler(tank.Editing{Tanks: tankStore{db: db}})))
	mux.Handle("PUT /api/tanks/{tankId}/visibility", protection.Handler(tankVisibilityHandler(tank.VisibilityChange{Tanks: tankStore{db: db}})))
	mux.Handle("DELETE /api/tanks/{tankId}", protection.Handler(tankDeleteHandler(tankStore{db: db})))
	mux.Handle("POST /api/tanks/{tankId}/components", protection.Handler(componentAdditionHandler(tank.ComponentAddition{Tanks: tankStore{db: db}})))
	mux.Handle("GET /api/tanks/{tankId}/components", tankComponentsHandler(tankStore{db: db}.ListOwnedComponents))
	mux.Handle("GET /api/tanks/{tankId}/component-history", ownComponentHistoryHandler(tankStore{db: db}))
	mux.Handle("PUT /api/tanks/{tankId}/components/{componentId}", protection.Handler(componentEditHandler(tank.ComponentEditing{Tanks: tankStore{db: db}})))
	mux.Handle("DELETE /api/tanks/{tankId}/components/{componentId}", protection.Handler(componentDeleteHandler(tankStore{db: db})))
	owner := tankStore{db: db}
	records := growthStore{tanks: owner, photoDirectory: "/var/lib/aquagraph/photos"}
	mux.Handle("POST /api/tanks/{tankId}/records", protection.Handler(growthPostHandler(owner, growth.Posting{Records: records})))
	mux.Handle("GET /api/tanks/{tankId}/records", growthTimelineHandler(records.ListOwnedRecords))
	mux.Handle("GET /api/public/tanks/{tankId}/records", growthTimelineHandler(records.ListPublicRecords))
	mux.Handle("GET /api/tanks/{tankId}/comparison", growthComparisonHandler(records.ListOwnedRecords))
	mux.Handle("GET /api/public/tanks/{tankId}/comparison", growthComparisonHandler(records.ListPublicRecords))
	mux.Handle("DELETE /api/tanks/{tankId}/records/{recordId}", protection.Handler(growthDeleteHandler(records)))
	mux.Handle("GET /api/tanks/{tankId}/records/{recordId}/photo", growthPhotoHandler(records))

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "ok\n")
}
