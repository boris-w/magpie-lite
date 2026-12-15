package edition

import "strings"

// OmitAsset is shared by the release packer and the page's script list.
// Keep the original stylesheets, translations and shared settings controls.
func OmitAsset(name string) bool {
	if !GatewayOnly {
		return false
	}
	switch name {
	case "plugins.js", "pluginpages.js", "plugindot.js", "plugincheckins.js",
		"plugins/sessions/client.js", "plugins/search/settings.js", "plugins/otel/page.js",
		"plugins/redact/client.js", "plugins/redact/demo.js", "plugins/redact/page.js",
		"gatewaymodepref.js", "accountdiscovery.js", "importapps.js", "autobackup.js", "syncfiles.js",
		"agentcli.js", "agentdisconnect.js", "agentsmanager.js", "agentsupdateall.js",
		"updatesource.js", "updatehook.js", "whatsnew.js", "clirow.js", "clibehind.js":
		return true
	}
	if strings.HasPrefix(name, "plugins/library/") {
		return strings.HasSuffix(name, ".js") && name != "plugins/library/i18n.js"
	}
	return strings.HasPrefix(name, "plugins/redact/xq_")
}
