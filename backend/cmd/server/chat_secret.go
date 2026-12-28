package main

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"

	"google.golang.org/api/option"
	"google.golang.org/api/secretmanager/v1"
)

// chatSecret refers to an entire secret, never to a user-supplied resource.
type chatSecret struct {
	path string
	opts []option.ClientOption
}

var chatSecretPath = regexp.MustCompile(`^projects/[a-zA-Z0-9_-]+/secrets/[a-zA-Z0-9_-]+$`)

func (s chatSecret) client(ctx context.Context) (*secretmanager.Service, error) {
	if !chatSecretPath.MatchString(s.path) {
		return nil, errors.New("invalid OPENAI_CHAT_SECRET")
	}
	return secretmanager.NewService(ctx, s.opts...)
}

func (s chatSecret) Read(ctx context.Context) (string, error) {
	client, err := s.client(ctx)
	if err != nil {
		return "", err
	}
	v, err := client.Projects.Secrets.Versions.Access(s.path + "/versions/latest").Context(ctx).Do()
	if err != nil {
		return "", err
	}
	if v.Payload == nil {
		return "", errors.New("empty secret")
	}
	data, err := base64.StdEncoding.DecodeString(v.Payload.Data)
	return string(data), err
}

func (s chatSecret) Save(ctx context.Context, key string) error {
	client, err := s.client(ctx)
	if err != nil {
		return err
	}
	payload := &secretmanager.SecretPayload{Data: base64.StdEncoding.EncodeToString([]byte(key))}
	_, err = client.Projects.Secrets.AddVersion(s.path, &secretmanager.AddSecretVersionRequest{Payload: payload}).Context(ctx).Do()
	return err
}
