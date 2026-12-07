package res

import "embed"

//go:embed agents.yml engines.yml driver.yml agent_skills.json
var Catalog embed.FS

//go:embed web_api_version.txt
var WebAPIVersion string
