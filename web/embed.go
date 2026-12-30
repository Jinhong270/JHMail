package web

import "embed"

//go:embed index.html app.js mail.js settings.js admin.js i18n.js styles.css mark.svg icons.svg art.svg
var Assets embed.FS
