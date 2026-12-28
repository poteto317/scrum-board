package main

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/api/secretmanager/v1"
)

// chatSecret refers to an entire secret, never to a user-supplied resource.
type chatSecret struct {
	path string
	opts []option.ClientOption
}

var chatSecretPath = regexp.MustCompile(`^projects/[a-zA-Z0-9_-]+/secrets/[a-zA-Z0-9_-]+$`)

func checkChatSecrets(getenv func(string) string) error {
	a, b := strings.TrimSpace(getenv("ANTHROPIC_CHAT_SECRET")), strings.TrimSpace(getenv("OPENAI_CHAT_SECRET"))
	for _, p := range []string{a, b} {
		if p != "" && !chatSecretPath.MatchString(p) {
			return errors.New("invalid AI key secret path")
		}
	}
	if a != "" && b != "" && (a == b || strings.Split(a, "/")[1] != strings.Split(b, "/")[1]) {
		return errors.New("AI keys require distinct secrets in the same project")
	}
	return nil
}

func (s chatSecret) client(ctx context.Context) (*secretmanager.Service, error) {
	if !chatSecretPath.MatchString(s.path) {
		return nil, errors.New("invalid chat secret path")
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

// ReadForUpdate checks a numbered version as well: latest may lag a just-completed write.
func (s chatSecret) ReadForUpdate(ctx context.Context) (string, error) {
	client, err := s.client(ctx)
	if err != nil {
		return "", err
	}
	prefix := s.path + "/versions/"
	latest, err := client.Projects.Secrets.Versions.Access(prefix + "latest").Context(ctx).Do()
	var version int64
	var key string
	if err == nil {
		if latest.Payload == nil {
			return "", errors.New("missing payload")
		}
		// Secret Manager may canonicalize the project ID to its number.
		parts := strings.Split(latest.Name, "/")
		if len(parts) != 6 || parts[0] != "projects" || parts[1] == "" || parts[2] != "secrets" || parts[3] != strings.Split(s.path, "/")[3] || parts[4] != "versions" {
			return "", errors.New("unexpected secret resource")
		}
		version, err = strconv.ParseInt(parts[5], 10, 64)
		if err != nil || version <= 0 {
			return "", errors.New("bad version")
		}
		data, err := base64.StdEncoding.DecodeString(latest.Payload.Data)
		if err != nil || strings.TrimSpace(string(data)) == "" {
			return "", errors.New("bad payload")
		}
		key = strings.TrimSpace(string(data))
	} else if !notFoundVersion(err) {
		return "", err
	}
	_, err = client.Projects.Secrets.Versions.Access(prefix + strconv.FormatInt(version+1, 10)).Context(ctx).Do()
	if !notFoundVersion(err) {
		return "", errors.New("latest version unconfirmed")
	}
	return key, nil
}
func notFoundVersion(err error) bool {
	var api *googleapi.Error
	return errors.As(err, &api) && api.Code == 404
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
