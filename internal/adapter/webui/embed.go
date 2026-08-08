package webui

import "embed"

// Assets embeds the browser SPA and local IM test client.
//
//go:embed assets/*
var Assets embed.FS
