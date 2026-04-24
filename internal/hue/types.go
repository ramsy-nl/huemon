package hue

type ResourceRef struct {
	RID   string `json:"rid"`
	RType string `json:"rtype"`
}

type Device struct {
	ID       string `json:"id"`
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
}

type Temperature struct {
	ID    string       `json:"id"`
	Owner ResourceRef  `json:"owner"`
	Temp  TempReading  `json:"temperature"`
}

type TempReading struct {
	Temperature      float64 `json:"temperature"`
	TemperatureValid bool    `json:"temperature_valid"`
}

type LightLevel struct {
	ID    string          `json:"id"`
	Owner ResourceRef     `json:"owner"`
	Light LightLevelRead  `json:"light"`
}

type LightLevelRead struct {
	LightLevel      int  `json:"light_level"`
	LightLevelValid bool `json:"light_level_valid"`
}

func (c *Client) Devices() ([]Device, error) {
	return getResources[Device](c, "/clip/v2/resource/device")
}

func (c *Client) Temperatures() ([]Temperature, error) {
	return getResources[Temperature](c, "/clip/v2/resource/temperature")
}

func (c *Client) LightLevels() ([]LightLevel, error) {
	return getResources[LightLevel](c, "/clip/v2/resource/light_level")
}
