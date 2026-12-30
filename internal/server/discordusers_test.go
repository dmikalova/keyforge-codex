package server

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/dmikalova/login/client"
)

// fakeDiscordUsers are the users of the login service by Discord account.
// A key with noDiscord in front is a user without a Discord account.
type fakeDiscordUsers map[string]client.ServiceUser

const noDiscord = "no-discord:"

func (f fakeDiscordUsers) RoleUsers(
	_ context.Context, secret, role string,
) ([]client.ServiceUser, error) {
	if secret != "login-key" {
		return nil, http.ErrNoCookie
	}

	var users []client.ServiceUser

	for _, u := range f {
		if u.HasRole(role) {
			users = append(users, client.ServiceUser{ID: u.ID, Name: u.Name})
		}
	}

	slices.SortFunc(
		users,
		func(a, b client.ServiceUser) int { return strings.Compare(a.Name, b.Name) },
	)

	return users, nil
}

func (f fakeDiscordUsers) UserByID(
	_ context.Context, secret, userID string,
) (client.ServiceUser, error) {
	if secret != "login-key" {
		return client.ServiceUser{}, http.ErrNoCookie
	}

	for discordID, u := range f {
		if u.ID == userID {
			if !strings.HasPrefix(discordID, noDiscord) {
				u.DiscordID = discordID
			}

			return u, nil
		}
	}

	return client.ServiceUser{}, client.ErrNoUser
}
