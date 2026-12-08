// Copyright 2021 Rubrik, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package shared

import (
	"context"
	"errors"
	"fmt"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/log"
)

const (
	// AppCloudAccountPrefix is the prefix of exocompute resource IDs holding
	// an application cloud account ID.
	AppCloudAccountPrefix = "app-"
)

// Client is the provider's RSC client, passed to resources and data sources
// when the provider is configured.
type Client struct {
	logger        log.Logger
	polarisClient *polaris.Client
	polarisErr    error
}

// NewClient returns a new Client for the specified credentials. If no RSC
// account can be found for the credentials, the error is deferred until the
// RSC client is requested by calling Polaris.
func NewClient(ctx context.Context, credentials string, cacheParams polaris.CacheParams) (*Client, error) {
	logger := newAPILogger(ctx)
	account, err := polaris.FindAccount(credentials, true)
	if err != nil && !errors.Is(err, polaris.ErrAccountNotFound) {
		return nil, err
	}
	var polarisClient *polaris.Client
	var accountErr error
	if err == nil {
		polarisClient, err = polaris.NewClientWithLoggerAndCacheParams(account, cacheParams, logger)
		if err != nil {
			return nil, err
		}
	} else {
		accountErr = err
	}

	return &Client{
		logger:        logger,
		polarisClient: polarisClient,
		polarisErr:    accountErr,
	}, nil
}

// NewTestClient returns a new Client wrapping the specified RSC client. It is
// intended for unit tests, which use an RSC client backed by a test server.
func NewTestClient(polarisClient *polaris.Client) *Client {
	return &Client{polarisClient: polarisClient}
}

// Flag returns true if the RSC feature flag is enabled.
func (c *Client) Flag(ctx context.Context, name core.FeatureFlagName) bool {
	ff, err := core.Wrap(c.polarisClient.GQL).FeatureFlag(ctx, name)
	return err == nil && ff.Enabled
}

// Logger returns the logger used by the client.
func (c *Client) Logger() log.Logger {
	return c.logger
}

// Polaris returns the RSC client. An error is returned if the provider has not
// been configured with RSC credentials.
func (c *Client) Polaris() (*polaris.Client, error) {
	// The client is nil when the Framework calls a resource, e.g. a state
	// upgrader, before the provider has been configured.
	if c == nil {
		return nil, errors.New("RSC functionality has not been configured: the provider has not been configured")
	}
	if c.polarisClient == nil {
		err := errors.New("RSC functionality has not been configured")
		if c.polarisErr != nil {
			err = fmt.Errorf("%s: %s", err, c.polarisErr)
		}
		return nil, err
	}

	return c.polarisClient, nil
}
