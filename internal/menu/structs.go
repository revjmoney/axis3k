package menu

// --- Record Structs (Modified for JSON Parsing) ---

// MenuRecord adapted for JSON parsing of .MNU files.
// Assumes JSON keys match the tags.
type MenuRecord struct {
	Title string `json:"TITLE"`
	// Fields expected from JSON .MNU
	ClrScrBefore bool   `json:"CLR"`
	ClsScrBefore bool   `json:"CLS"`
	UsePrompt    bool   `json:"USEPROMPT"`
	Prompt1      string `json:"PROMPT1"`
	Prompt2      string `json:"PROMPT2"`
	Fallback     string `json:"FALLBACK"`
	ACS          string `json:"ACS"`
	Password     string `json:"PASS"`
	// ForceHotKey makes the menu take single-key input for every caller,
	// whatever their Hot Keys setting.
	ForceHotKey bool `json:"FORCEHOTKEY"`
	// HelpMenu is the menu's help screen (ViSiON/2 HelpMenu), shown from the
	// theme's ansi folder when the caller presses ? and no command uses ?.
	HelpMenu string `json:"HELPMENU"`
	// ForceHelpLevel shows HelpMenu instead of the menu screen to callers at
	// or below this level (ViSiON/2 ForceHelpLevel); 0 turns it off.
	ForceHelpLevel int `json:"FORCEHELPLEVEL"`
	// MesConf and FileConf switch the caller to that conference on entering
	// the menu (ViSiON/2 Mes_Conf and File_Conf); 0 leaves it alone.
	MesConf  int `json:"MES_CONF"`
	FileConf int `json:"FILE_CONF"`
	// Hide keeps the menu's screen off, showing only the prompt.
	Hide bool `json:"HIDE"`
	// NoPause turns the caller's More prompts off while the menu's screen
	// is drawn, so a long screen is not stopped part way.
	NoPause bool `json:"NOPAUSE"`
}

// GetClrScrBefore reports whether the screen is cleared before the menu is
// shown; either the CLR or the CLS key in the menu file turns it on.
func (mr *MenuRecord) GetClrScrBefore() bool { return mr.ClrScrBefore || mr.ClsScrBefore }

// GetUsePrompt reports whether the menu displays its prompt (Prompt1/Prompt2)
// before reading a command; it reflects the USEPROMPT key in the menu file.
func (mr *MenuRecord) GetUsePrompt() bool { return mr.UsePrompt }
