package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/keybase/go-keychain"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const serviceName = "local.youtube-analytics-mcp"
const readYT = "https://www.googleapis.com/auth/youtube.readonly"
const readAnalytics = "https://www.googleapis.com/auth/yt-analytics.readonly"

type client struct {
	ChannelID string `json:"channel_id,omitempty"`
	ID        string `json:"client_id"`
	Secret    string `json:"client_secret"`
	Refresh   string `json:"refresh_token,omitempty"`
}

func (c client) config() oauth2.Config {
	return oauth2.Config{ClientID: c.ID, ClientSecret: c.Secret, Endpoint: google.Endpoint, Scopes: []string{readYT, readAnalytics}}
}

func identity(profile string) keychain.Item {
	item := keychain.NewItem()
	item.SetSecClass(keychain.SecClassGenericPassword)
	item.SetService(serviceName)
	if profile == "" {
		profile = "default"
	}
	item.SetAccount(profile)
	return item
}
func (c client) save(profile string) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	item := identity(profile)
	item.SetData(data)
	item.SetSynchronizable(keychain.SynchronizableNo)
	item.SetAccessible(keychain.AccessibleWhenUnlockedThisDeviceOnly)
	err = keychain.AddItem(item)
	if err == keychain.ErrorDuplicateItem {
		changes := keychain.NewItem()
		changes.SetData(data)
		return keychain.UpdateItem(identity(profile), changes)
	}
	return err
}
func loadClient(profile string) (client, error) {
	q := identity(profile)
	q.SetMatchLimit(keychain.MatchLimitOne)
	q.SetReturnData(true)
	entries, err := keychain.QueryItem(q)
	if err != nil {
		return client{}, fmt.Errorf("Keychain read failed (%w). Unlock the login keychain or run auth", err)
	}
	var c client
	if len(entries) != 1 || json.Unmarshal(entries[0].Data, &c) != nil || c.Refresh == "" || c.ID == "" || c.Secret == "" {
		return client{}, errors.New("run auth with the Desktop OAuth client JSON first")
	}
	if !channelPattern.MatchString(c.ChannelID) || (profile != "" && c.ChannelID != profile) {
		return client{}, errors.New("saved channel does not match this profile. Run auth again")
	}
	return c, nil
}

func parseDesktop(data []byte) (client, error) {
	var file struct {
		Installed client `json:"installed"`
	}
	if json.Unmarshal(data, &file) != nil || !strings.HasSuffix(file.Installed.ID, ".apps.googleusercontent.com") || file.Installed.Secret == "" {
		return client{}, errors.New("expected a Google Desktop app OAuth JSON")
	}
	return client{ID: file.Installed.ID, Secret: file.Installed.Secret}, nil
}

func authorize(ctx context.Context, path, profile string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.New("cannot read the desktop OAuth client file")
	}
	c, err := parseDesktop(data)
	if err != nil {
		return err
	}
	config := c.config()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host := listener.Addr().String()
	config.RedirectURL = "http://" + host + "/"
	state := rand.Text()
	verifier := oauth2.GenerateVerifier()
	done := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != host || r.URL.Query().Get("state") != state {
			http.Error(w, "Invalid callback", 400)
			return
		}
		err := finishAuth(ctx, c, config, r.URL.Query().Get("code"), verifier, profile)
		if err != nil {
			http.Error(w, err.Error(), 400)
		} else {
			io.WriteString(w, "YouTube connected. You can close this tab.")
		}
		done <- err
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			done <- err
		}
	}()
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		srv.Shutdown(shutdown)
	}()
	link := config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "select_account consent"))
	if err := exec.Command("/usr/bin/open", link).Run(); err != nil {
		return errors.New("could not open your browser for Google consent")
	}
	fmt.Fprintln(os.Stderr, "Choose the owner account and the intended YouTube channel in the browser. Waiting for up to five minutes.")
	select {
	case <-ctx.Done():
		return errors.New("Google sign-in expired or cancelled. Run auth again")
	case err := <-done:
		return err
	}
}
func finishAuth(ctx context.Context, c client, cfg oauth2.Config, code, verifier, profile string) error {
	if code == "" {
		return errors.New("authorization declined or cancelled")
	}
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil || tok.RefreshToken == "" {
		return errors.New("Google token exchange failed or no offline access was granted. Run auth again")
	}
	if granted, ok := tok.Extra("scope").(string); ok {
		seen := map[string]bool{}
		for _, s := range strings.Fields(granted) {
			seen[s] = true
		}
		if len(seen) != 2 || !seen[readYT] || !seen[readAnalytics] {
			return errors.New("expected only the two YouTube read permissions. Check consent and run auth again")
		}
	}
	api, err := services(ctx, cfg.Client(ctx, tok), profile)
	if err != nil {
		return err
	}
	channel, err := api.channel(ctx)
	if err != nil {
		return err
	}
	c.ChannelID = channel.Id
	c.Refresh = tok.RefreshToken
	if err := c.save(profile); err != nil {
		return errors.New("could not store authorization in macOS Keychain")
	}
	fmt.Fprintln(os.Stderr, "Connected YouTube channel", c.ChannelID)
	return nil
}
