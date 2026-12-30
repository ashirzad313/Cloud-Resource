package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

// Lab credentials stay in memory. Never log the body or forward tokens to a redirect.
type api struct {
	token string
}

func (a *api) request(ctx context.Context, path, key string, body any, dest any) error {
	method := "GET"
	var data []byte
	if body != nil {
		method = "POST"
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://127.0.0.1:8080"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: API unavailable", method, path)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: HTTP %d", method, path, res.StatusCode)
	}
	if v, ok := dest.(*vm.VirtualMachine); ok {
		var fresh vm.VirtualMachine
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&fresh); err != nil || fresh.ID == "" {
			return errors.New("invalid VM response")
		}
		*v = fresh
	} else if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(dest); err != nil {
		return errors.New("invalid API response")
	}
	if method == "POST" && path != "/auth/login" {
		fmt.Println(method, path, res.Status)
	}
	return nil
}

func (a *api) login(ctx context.Context, input io.Reader) error {
	credentials := bufio.NewScanner(input)
	if !credentials.Scan() {
		return errors.New("local API email required")
	}
	email := credentials.Text()
	if !credentials.Scan() {
		return errors.New("local API password required")
	}
	var token auth.AccessToken
	err := a.request(ctx, "/auth/login", "", map[string]string{
		"email": email, "password": credentials.Text(),
	}, &token)
	if err != nil {
		return err
	}
	if token.AccessToken == "" {
		return errors.New("API token missing")
	}
	a.token = token.AccessToken
	return nil
}

func (a *api) events(ctx context.Context, id string) error {
	var events []vm.Event
	if err := a.request(ctx, "/vms/"+id+"/events", "", nil, &events); err != nil {
		return err
	}
	for _, event := range events {
		fmt.Printf("event %d  %s -> %s\n", event.ID, event.FromStatus, event.ToStatus)
	}
	return nil
}
