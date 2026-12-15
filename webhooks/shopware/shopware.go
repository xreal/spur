// Package shopware builds the Shopware 6 plugin that sends a shop's orders.
// Shopware's own webhooks carry the whole order with its buyer, so a small
// plugin reads the few figures inside the shop and posts order messages.
package shopware

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"
)

//go:embed plugin
var source embed.FS

const (
	// PluginName is the plugin's technical name and, as Shopware wants it,
	// the one folder of its archive.
	PluginName = "SpurConnect"

	settingsFile = "src/Resources/config/config.xml"
)

// Settings connect a downloaded plugin to its site. They are the defaults of
// its configuration, so it works once activated and can still be changed.
type Settings struct {
	WebhookURL string
	Secret     string
	ScriptURL  string
	SiteKey    string
}

// Plugin is the zip archive a merchant uploads in Shopware's admin. Its files
// date from now, so PHP reads an updated plugin instead of its cached one.
func Plugin(settings Settings, now time.Time) ([]byte, error) {
	plugin, err := fs.Sub(source, "plugin")
	if err != nil {
		return nil, err
	}

	var archive bytes.Buffer
	files := zip.NewWriter(&archive)
	err = fs.WalkDir(plugin, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(plugin, path)
		if err != nil {
			return err
		}
		if path == settingsFile {
			content = settings.fill(content)
		}
		file, err := files.CreateHeader(&zip.FileHeader{Name: PluginName + "/" + path, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		_, err = file.Write(content)

		return err
	})
	if err := errors.Join(err, files.Close()); err != nil {
		return nil, fmt.Errorf("shopware: pack the plugin: %w", err)
	}

	return archive.Bytes(), nil
}

func (s Settings) fill(config []byte) []byte {
	return []byte(strings.NewReplacer(
		"{{webhookUrl}}", escape(s.WebhookURL),
		"{{secret}}", escape(s.Secret),
		"{{scriptUrl}}", escape(s.ScriptURL),
		"{{siteKey}}", escape(s.SiteKey),
	).Replace(string(config)))
}

func escape(value string) string {
	var escaped strings.Builder
	_ = xml.EscapeText(&escaped, []byte(value)) // A strings.Builder never fails to write.

	return escaped.String()
}
