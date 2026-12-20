package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ClassicConfigFile is the file, under the config directory, holding the
// settings for the classic ViSiON/2 features AXiS/3K brought back: Top
// Five, the daily log, ELIZA, private files and the file-point economy.
const ClassicConfigFile = "classic.json"

// ClassicConfig is configs/classic.json. Every field has a working default,
// so a board without the file behaves as the shipped template does.
type ClassicConfig struct {
	// ElizaFallback offers a chat with ELIZA, ViSiON/2's "fake chat", when
	// PAGESYSOP gets no answer or the SysOp is unavailable.
	ElizaFallback bool `json:"elizaFallback"`
	// ElizaName is who the caller is told they are chatting with.
	ElizaName string `json:"elizaName"`

	// TopFiveLayout is TOPFIVE's default display layout, 1-4 (see
	// TOPFIVE in the menu command reference). TopFiveCount is how many
	// callers each board lists.
	TopFiveLayout int `json:"topFiveLayout"`
	TopFiveCount  int `json:"topFiveCount"`

	// DailyLogDays is how many days DAILYLOG shows when not told.
	DailyLogDays int `json:"dailyLogDays"`

	// MaxQwkPerArea caps how many messages one QWK packet takes from each
	// area, the ViSiON/2 MG setting; 0 keeps the QWK service's own cap. A
	// caller's own CFG_QWKMAX setting, when lower, wins.
	MaxQwkPerArea int `json:"maxQwkPerArea"`

	// TransferLogKeep is how many entries the transfer log keeps.
	TransferLogKeep int `json:"transferLogKeep"`

	// FilePoints is the ViSiON/2 file-point economy. Off by default.
	FilePoints FilePointsConfig `json:"filePoints"`
}

// FilePointsConfig is the file-point economy and download limits. With
// Enabled false nothing here is enforced or charged; the other values are
// kept so a sysop can tune them before switching it on.
type FilePointsConfig struct {
	Enabled bool `json:"enabled"`
	// DownloadCost is the points charged per file downloaded, and
	// DownloadCostPerMB the points per started megabyte on top.
	DownloadCost      int `json:"downloadCost"`
	DownloadCostPerMB int `json:"downloadCostPerMB"`
	// UploadReward is the points given per file uploaded, and
	// UploadRewardPerMB the points per started megabyte on top.
	UploadReward      int `json:"uploadReward"`
	UploadRewardPerMB int `json:"uploadRewardPerMB"`
	// DailyKBLimit caps the kilobytes a caller may download in a day; 0 is
	// no cap.
	DailyKBLimit int `json:"dailyKBLimit"`
	// RatioEnforced requires callers to keep uploading: MinUploadRatio is
	// the percentage of files uploaded to files downloaded (0 = no file
	// ratio), MinKBRatio the same for kilobytes, and RatioFreeDownloads the
	// downloads anyone gets before a ratio applies.
	RatioEnforced      bool `json:"ratioEnforced"`
	MinUploadRatio     int  `json:"minUploadRatio"`
	MinKBRatio         int  `json:"minKBRatio"`
	RatioFreeDownloads int  `json:"ratioFreeDownloads"`
	// ExemptLevel is the access level at and above which nothing is
	// charged or limited; 0 exempts nobody.
	ExemptLevel int `json:"exemptLevel"`
}

// DefaultClassicConfig is the shipped classic.json.
func DefaultClassicConfig() ClassicConfig {
	return ClassicConfig{
		ElizaFallback:   true,
		ElizaName:       "the SysOp's assistant",
		TopFiveLayout:   1,
		TopFiveCount:    5,
		DailyLogDays:    14,
		TransferLogKeep: 1000,
		FilePoints: FilePointsConfig{
			Enabled:            false,
			DownloadCost:       1,
			UploadReward:       2,
			RatioFreeDownloads: 10,
			ExemptLevel:        250,
		},
	}
}

// LoadClassicConfig reads configs/classic.json. A missing file is the
// defaults with no error; values the file leaves out keep their defaults,
// and out-of-range ones are put back in range.
func LoadClassicConfig(configPath string) (ClassicConfig, error) {
	cfg := DefaultClassicConfig()
	b, err := os.ReadFile(filepath.Join(configPath, ClassicConfigFile))
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("reading %s: %w", ClassicConfigFile, err)
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return DefaultClassicConfig(), fmt.Errorf("parsing %s: %w", ClassicConfigFile, err)
	}
	cfg.normalize()
	return cfg, nil
}

func (c *ClassicConfig) normalize() {
	def := DefaultClassicConfig()
	if c.TopFiveLayout < 1 || c.TopFiveLayout > 4 {
		c.TopFiveLayout = def.TopFiveLayout
	}
	if c.TopFiveCount <= 0 || c.TopFiveCount > 25 {
		c.TopFiveCount = def.TopFiveCount
	}
	if c.DailyLogDays <= 0 || c.DailyLogDays > 366 {
		c.DailyLogDays = def.DailyLogDays
	}
	if c.MaxQwkPerArea < 0 {
		c.MaxQwkPerArea = 0
	}
	if c.TransferLogKeep <= 0 {
		c.TransferLogKeep = def.TransferLogKeep
	}
	if c.ElizaName == "" {
		c.ElizaName = def.ElizaName
	}
	fp := &c.FilePoints
	for _, v := range []*int{&fp.DownloadCost, &fp.DownloadCostPerMB, &fp.UploadReward, &fp.UploadRewardPerMB, &fp.DailyKBLimit, &fp.MinUploadRatio, &fp.MinKBRatio, &fp.RatioFreeDownloads, &fp.ExemptLevel} {
		if *v < 0 {
			*v = 0
		}
	}
}
