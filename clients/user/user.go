// Package user is the client for the platform's built-in user service.
//
// Build one from a connected platform client and call it:
//
//	platform, err := client.New(ctx, platformURL)
//	if err != nil {
//	    return err
//	}
//	defer platform.Close()
//
//	users := user.New(platform)
//	u, err := users.Get(ctx, id)
//
// The gRPC dial to the user service happens behind the scenes — the platform
// catalog resolves its address, so nothing here hardcodes a host.
package user

import (
	"context"

	"github.com/neokarl/sdk-go/client"
	userv1 "platform/clients/user/v1"
)

// serviceID is the user service's id in the platform catalog.
const serviceID = "user"

// User is a user record. It aliases the generated type so callers import only
// this package.
type User = userv1.User

// Client calls the platform's user service.
type Client struct{ platform *client.Client }

// New builds a user-service client over a connected platform client.
func New(platform *client.Client) *Client { return &Client{platform: platform} }

// Get looks up a user by id.
func (c *Client) Get(ctx context.Context, id string) (*User, error) {
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	resp, err := svc.GetUser(ctx, &userv1.GetUserRequest{Id: id})
	if err != nil {
		return nil, err
	}
	return resp.GetUser(), nil
}

// GetByUsername looks up a user by username.
func (c *Client) GetByUsername(ctx context.Context, username string) (*User, error) {
	svc, err := c.service()
	if err != nil {
		return nil, err
	}
	resp, err := svc.GetUserByUsername(ctx, &userv1.GetUserByUsernameRequest{Username: username})
	if err != nil {
		return nil, err
	}
	return resp.GetUser(), nil
}

// service resolves a connection to the user service. Connections are pooled by
// the platform client, so this is cheap per call.
func (c *Client) service() (userv1.UserServiceClient, error) {
	conn, err := c.platform.Conn(serviceID)
	if err != nil {
		return nil, err
	}
	return userv1.NewUserServiceClient(conn), nil
}
