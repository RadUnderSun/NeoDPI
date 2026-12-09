package appctx

import (
	"neodpi/internal/fileutils"
	"neodpi/internal/runner"
)

type AppContext struct {
	Config *fileutils.Config
	Runner *runner.Runner
}

func (c *AppContext) Save() {
	fileutils.SaveConfig(c.Config)
}