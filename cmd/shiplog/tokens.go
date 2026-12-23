package main

import (
	"context"
	"time"

	"github.com/junkerderprovinz/shiplog/internal/config"
	"github.com/junkerderprovinz/shiplog/internal/summarize"
	"github.com/junkerderprovinz/shiplog/internal/tokens"
)

// tokenList is the tokens of the settings with who judges them. The OpenRouter
// key counts only while OpenRouter is chosen, since nothing goes there
// otherwise. It can change while the engine runs, the others cannot.
func tokenList(cfg config.Config) []tokens.Token {
	dockerHub := ""
	if cfg.DockerHubUser != "" && cfg.DockerHubToken != "" {
		dockerHub = cfg.DockerHubUser + ":" + cfg.DockerHubToken
	}
	return []tokens.Token{
		{
			ID: "github", Name: "GitHub token", Page: "https://github.com/junkerderprovinz/shiplog#github-token",
			Secret: func() string { return cfg.GithubToken }, Ask: tokens.GitHub,
		},
		{
			ID: "dockerhub", Name: "Docker Hub token", Page: "https://app.docker.com/settings/personal-access-tokens",
			Secret: func() string { return dockerHub }, Ask: tokens.DockerHub,
		},
		{
			ID: "openrouter", Name: "OpenRouter key", Page: "https://openrouter.ai/settings/keys",
			Secret: func() string {
				if cfg.AIProvider != "openrouter" {
					return ""
				}
				key, _ := summarize.KeyFile{Path: cfg.OpenRouterKeyFile}.Load()
				return key
			},
			Ask: askOpenRouter,
		},
	}
}

func askOpenRouter(ctx context.Context, key string) (time.Time, error) {
	at, err := summarize.OpenRouterKeyExpiration(ctx, key)
	if err != nil && summarize.ProblemCode(err) == "invalid_key" {
		return at, tokens.ErrRejected
	}
	return at, err
}
