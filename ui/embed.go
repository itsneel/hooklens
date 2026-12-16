// Package ui bundles the dashboard in the Hooklens binary.
package ui

import "embed"

//go:embed index.html style.css app.js
var Assets embed.FS
