package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/term"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/fileimport"
)

func cmdFilesImport(args []string) {
	fs := flag.NewFlagSet("files import", flag.ExitOnError)
	dir := fs.String("dir", "", "Source directory containing files to import (required)")
	areaTag := fs.String("area", "", "Target file area tag, e.g. GENERAL (required)")
	uploader := fs.String("uploader", "Sysop", "Uploader handle")
	dataDir := fs.String("data", "data", "Data directory")
	configDir := fs.String("config", "configs", "Config directory")
	zipLabDir := fs.String("ziplab-dir", "", "ZipLab files folder (default: ziplab beside --config)")
	moveFiles := fs.Bool("move", false, "Move files instead of copying (each source file is removed only after it is imported)")
	dryRun := fs.Bool("dry-run", false, "Show what would be imported without making changes (scans read-only)")
	noDIZ := fs.Bool("no-diz", false, "Skip FILE_ID.DIZ extraction from archives")
	preserveDates := fs.Bool("preserve-dates", false, "Use file modification time as upload date")
	filesBBS := fs.Bool("files-bbs", false, "Take descriptions from a FILES.BBS list in --dir (FILE_ID.DIZ is used for files it does not describe)")
	noZipLab := fs.Bool("no-ziplab", false, "Do not run ZipLab (virus scan, ad file) on the files")
	progress := fs.String("progress", "", "Progress display: live (redrawn in place) or plain (default: live on a terminal)")

	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: helper files import [options]\n\n")
		fmt.Fprintf(os.Stderr, "Bulk import files from a directory into a file area. Each file is staged\n")
		fmt.Fprintf(os.Stderr, "in a temp folder and run through ZipLab (when ziplab.json has it on) before\n")
		fmt.Fprintf(os.Stderr, "it goes in; infected or damaged files are left out.\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		fs.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  helper files import --dir /mnt/cdrom/files --area GENERAL\n")
		fmt.Fprintf(os.Stderr, "  helper files import --dir ~/staging --area UTILS --preserve-dates --dry-run\n")
		fmt.Fprintf(os.Stderr, "  helper files import --dir /tmp/incoming --area UPLOADS --move --uploader Admin\n")
	}
	_ = fs.Parse(args) // ExitOnError: Parse exits the program on failure

	if *dir == "" || *areaTag == "" {
		fmt.Fprintf(os.Stderr, "Error: --dir and --area are required\n\n")
		fs.Usage()
		os.Exit(1)
	}
	live := term.IsTerminal(int(os.Stdout.Fd()))
	switch strings.ToLower(*progress) {
	case "":
	case "live":
		live = true
	case "plain":
		live = false
	default:
		fmt.Fprintf(os.Stderr, "Error: --progress must be live or plain\n")
		os.Exit(2)
	}

	areas, err := loadFileAreas(*configDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading file areas: %v\n", err)
		os.Exit(1)
	}
	area := findAreaByTag(areas, *areaTag)
	if area == nil {
		fmt.Fprintf(os.Stderr, "Error: file area %q not found\n", *areaTag)
		fmt.Fprintf(os.Stderr, "\nAvailable areas:\n")
		for _, a := range areas {
			fmt.Fprintf(os.Stderr, "  %-12s %s\n", a.Tag, a.Name)
		}
		os.Exit(1)
	}

	opts := fileimport.Options{
		SourceDir: *dir, AreaTag: area.Tag, Uploader: *uploader, DataDir: *dataDir, ConfigDir: *configDir,
		ZipLabDir: *zipLabDir, Move: *moveFiles, DryRun: *dryRun, NoDIZ: *noDIZ, PreserveDates: *preserveDates,
		FilesBBS: *filesBBS, Scan: !*noZipLab && fileimport.ScanDefault(*configDir),
	}
	mode := "COPY"
	switch {
	case *dryRun:
		mode = "DRY RUN"
	case *moveFiles:
		mode = "MOVE"
	}
	scan := "off"
	if opts.Scan {
		scan = "on (each file is staged and scanned first)"
	}
	fmt.Printf("Import to: %s (%s)\n", area.Name, area.Tag)
	fmt.Printf("Source:    %s\n", *dir)
	fmt.Printf("Uploader:  %s\n", *uploader)
	fmt.Printf("Mode:      %s\n", mode)
	fmt.Printf("ZipLab:    %s\n\n", scan)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	width := 79
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 20 {
		width = w - 1
	}
	shown := false
	hooks := fileimport.Hooks{
		Result: func(r fileimport.Result) {
			if live && shown {
				fmt.Print("\r\x1b[K")
			}
			fmt.Println(fileimport.ResultLine(r))
			shown = false
		},
	}
	if live {
		hooks.Progress = func(p fileimport.Progress) {
			fmt.Print("\r\x1b[K" + fileimport.ProgressLine(p, width))
			shown = true
		}
	}
	sum, err := fileimport.Run(ctx, opts, hooks)
	if live && shown {
		fmt.Print("\r\x1b[K")
	}
	if sum != nil {
		if sum.Candidates == 0 {
			fmt.Println("No importable files found in source directory.")
		}
		fmt.Println()
		for _, l := range fileimport.SummaryLines(sum) {
			fmt.Println(l)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nError: %v\n", err)
		os.Exit(1)
	}
	if sum.Counts.Infected > 0 || sum.Counts.Errors > 0 {
		os.Exit(3)
	}
}

// The helpers below are the engine's, under the names this command's tests
// and the reextractdiz command use.

func shouldSkipFile(name string) bool { return fileimport.ShouldSkipFile(name) }

func findAreaByTag(areas []file.FileArea, tag string) *file.FileArea {
	return fileimport.FindAreaByTag(areas, tag)
}

func loadFileAreas(configDir string) ([]file.FileArea, error) {
	return fileimport.LoadFileAreas(configDir)
}

func copyFile(src, dst string) error { return fileimport.CopyFile(src, dst) }

func moveFile(src, dst string) error { return fileimport.MoveFile(src, dst) }

func formatSize(bytes int64) string { return fileimport.FormatSize(bytes) }

// dizPreview returns the first line of a FILE_ID.DIZ description for dry-run
// output, cut to maxRunes characters with a trailing "..." when it is longer.
func dizPreview(desc string, maxRunes int) string { return fileimport.DIZPreview(desc, maxRunes) }

func readFilesBBS(dir string) (map[string]string, error) { return fileimport.ReadFilesBBS(dir) }
