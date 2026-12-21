package main

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/qatest"
)

func TestMain(m *testing.M) {
	if bin := os.Getenv("LOGIN_QA_APP"); bin != "" {
		qatest.Main(m, bin)
	}
	os.Exit(m.Run())
}

func TestLogin(t *testing.T) {
	if os.Getenv("LOGIN_QA_APP") == "" {
		t.Skip("QA app not configured")
	}
	app := qatest.App(t)
	app.Settle()
	tabs := app.Find(qa.ID("tabs"))
	names := []string{"left", "top", "inside"}
	shot := func(prefix, suffix string) {
		for i, name := range names {
			tabs.Select(i)
			app.Settle()
			if suffix != "" {
				if got := app.Find(qa.ID(name + "-0")).Node().Value; got != "anna@example.com" {
					t.Fatalf("%s email: %q", name, got)
				}
			}
			time.Sleep(500 * time.Millisecond)
			app.Shot(prefix + "-" + name + suffix)
		}
	}
	if app.Find(qa.ID("login")).Node().Enabled {
		t.Fatal("login enabled with empty fields")
	}
	shot("login", "")
	empty := app.Find(qa.ID("inside-0")).Node().Bounds
	tabs.Select(0)
	app.Find(qa.ID("left-0")).Type("anna@example.com")
	app.Find(qa.ID("left-1")).Type("secret")
	app.Settle()
	if !app.Find(qa.ID("login")).Node().Enabled {
		t.Fatal("login disabled with filled fields")
	}
	shot("login", "-filled")
	app.State("mode", "index", 1)
	app.Settle()
	if app.Find(qa.ID("login")).Node().Enabled {
		t.Fatal("registration enabled with empty fields")
	}
	for i := 0; i < 5; i++ {
		app.Find(qa.ID(fmt.Sprintf("inside-%d", i))).Type("")
	}
	shot("register", "")
	tabs.Select(0)
	for i, value := range []string{"anna@example.com", "secret", "Анна", "Иванова", "+79991234567"} {
		app.Find(qa.ID(fmt.Sprintf("left-%d", i))).Type(value)
	}
	app.Settle()
	if app.Find(qa.ID("login")).Node().Enabled {
		t.Fatal("registration enabled without terms")
	}
	app.Find(qa.ID("terms")).Click()
	app.Settle()
	if !app.Find(qa.ID("login")).Node().Enabled {
		t.Fatal("registration requires optional news")
	}
	app.Find(qa.ID("news")).Click()
	app.Settle()
	if !app.Find(qa.ID("login")).Node().Enabled {
		t.Fatal("registration disabled with terms")
	}
	shot("register", "-filled")
	app.State("mode", "index", 0)
	app.Settle()
	app.State("mode", "index", 1)
	app.Settle()
	if !*app.Find(qa.ID("terms")).Node().Checked || !*app.Find(qa.ID("news")).Node().Checked {
		t.Fatal("consents were lost")
	}
	insideEmail := app.Find(qa.ID("inside-0"))
	if got := insideEmail.Node().Bounds; got[1] != empty[1]+9 {
		t.Fatalf("filled position: %v, empty: %v", got, empty)
	}
	insideEmail.Type("")
	if got := insideEmail.Node().Bounds; got[1] != empty[1] {
		t.Fatalf("cleared position: %v, empty: %v", got, empty)
	}
	if app.Find(qa.ID("login")).Node().Enabled {
		t.Fatal("registration enabled after clearing")
	}
	var errors []string
	if err := json.Unmarshal(app.State("errors"), &errors); err != nil {
		t.Fatal(err)
	}
	if len(errors) != 0 {
		t.Fatalf("GOWT errors: %v", errors)
	}
}
