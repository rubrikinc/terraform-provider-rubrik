// Copyright 2026 Rubrik, Inc.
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

package acctest

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	"github.com/hashicorp/terraform-plugin-mux/tf6muxserver"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// SHA256Hex matches the lowercase hex-encoded SHA-256 digest used for the data
// source's id attribute.
var SHA256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ProviderFactories returns the SDKv2 provider factories for acceptance tests
// using the SDKv2 provider p.
func ProviderFactories(p *schema.Provider) map[string]func() (*schema.Provider, error) {
	return map[string]func() (*schema.Provider, error){
		"polaris": func() (*schema.Provider, error) {
			return p, nil
		},
	}
}

// ProtoV6ProviderFactories returns the protocol version 6 provider factories
// for acceptance tests, muxing the SDKv2 provider sdk with the Framework
// provider fw.
func ProtoV6ProviderFactories(sdk *schema.Provider, fw provider.Provider) map[string]func() (tfprotov6.ProviderServer, error) {
	newMuxedProviderServer := func() (tfprotov6.ProviderServer, error) {
		ctx := context.Background()

		sdkProviderV6, err := tf5to6server.UpgradeServer(ctx, sdk.GRPCProvider)
		if err != nil {
			return nil, err
		}

		providers := []func() tfprotov6.ProviderServer{
			providerserver.NewProtocol6(fw),
			func() tfprotov6.ProviderServer {
				return sdkProviderV6
			},
		}
		muxServer, err := tf6muxserver.NewMuxServer(ctx, providers...)
		if err != nil {
			return nil, err
		}

		return muxServer.ProviderServer(), nil
	}

	return map[string]func() (tfprotov6.ProviderServer, error){
		"polaris": newMuxedProviderServer,
		"rubrik":  newMuxedProviderServer,
	}
}
