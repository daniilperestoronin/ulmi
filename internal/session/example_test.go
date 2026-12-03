package session_test

import (
	"context"
	"fmt"
	"os"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func ExampleOpenContext() {
	dir, err := os.MkdirTemp("", "ulmi-session-example")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(dir)

	st, err := session.OpenContext(context.Background(), config.SessionsConfig{
		Storage: "json",
		Path:    dir,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	defer st.Close()
	fmt.Println("ok")
	// Output:
	// ok
}

func ExampleStore_Save() {
	dir, err := os.MkdirTemp("", "ulmi-session-save")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(dir)

	st, err := session.OpenContext(context.Background(), config.SessionsConfig{
		Storage: "json",
		Path:    dir,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	defer st.Close()

	s := &session.Session{Title: "demo"}
	if err := st.Save(context.Background(), s); err != nil {
		fmt.Println(err)
		return
	}
	got, err := st.Load(context.Background(), s.ID)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(got.Title)
	// Output:
	// demo
}
