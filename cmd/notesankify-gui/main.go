package main

import (
	"context"
	"errors"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/kpauljoseph/notesankify/assets/bundle"
	"github.com/kpauljoseph/notesankify/internal/filerepo"
	"github.com/kpauljoseph/notesankify/pkg/updater"
	"github.com/kpauljoseph/notesankify/pkg/utils"
	"github.com/kpauljoseph/notesankify/pkg/version"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kpauljoseph/notesankify/internal/anki"
	"github.com/kpauljoseph/notesankify/internal/pdf"
	"github.com/kpauljoseph/notesankify/internal/scanner"
	"github.com/kpauljoseph/notesankify/pkg/logger"
	"github.com/kpauljoseph/notesankify/pkg/models"
)

type ProcessingMode int

const (
	ModeProcessAll ProcessingMode = iota
	ModeOnlyMarkers
	ModeOnlyDimensions
	ModeBoth
)

const (
	appID            = "com.notesankify.app"
	prefAutoDownload = "updates.auto_download"
	// prefLastCheckDay is the UTC day of the last successful update check,
	// from which the first-check flags are worked out. It stays on this
	// machine.
	prefLastCheckDay = "updater.lastCheckDay"
)

type NotesAnkifyGUI struct {
	// Core components
	window       fyne.Window
	log          *logger.Logger
	processor    *pdf.Processor
	scanner      *scanner.DirectoryScanner
	ankiService  *anki.Service
	mutex        sync.Mutex
	logFileName  string
	app          fyne.App
	updates      *updater.Manager
	processing   atomic.Bool
	pendingReady *updater.ReadyUpdate

	// Processing settings
	processingMode ProcessingMode
	dimensions     models.PageDimensions

	// UI components
	dirEntry        *widget.Entry
	rootDeckEntry   *widget.Entry
	modeSelect      *widget.Select
	widthEntry      *widget.Entry
	heightEntry     *widget.Entry
	outputDirEntry  *widget.Entry
	dimContainer    *fyne.Container
	verboseCheck    *widget.Check
	autoUpdateCheck *widget.Check
	progress        *widget.ProgressBarInfinite
	status          *widget.Label
}

func NewNotesAnkifyGUI() *NotesAnkifyGUI {
	log, logFileName, err := setupLogging()
	if err != nil {
		log = logger.New(logger.WithPrefix("[notesankify-gui] "))
		fmt.Printf("Warning: Failed to set up logging: %v\n", err)
	}

	notesankifyApp := app.NewWithID(appID)
	// Must run after app.NewWithID, which registers Fyne's default file repository.
	if err := filerepo.Register(); err != nil {
		log.Info("Folder dialog will read directories to check them: %v", err)
	}
	if err := updater.RemoveLeftovers(runtime.GOOS, updater.OSProbe{}); err != nil {
		log.Info("Could not remove the previous version's leftovers: %v", err)
	}
	window := notesankifyApp.NewWindow("NotesAnkify")
	if bundledIcon := bundle.ResourceIcon256Png; err == nil {
		notesankifyApp.SetIcon(bundledIcon)
		window.SetIcon(bundledIcon)
	}

	dimensions := models.PageDimensions{
		Width:  utils.GOODNOTES_STANDARD_FLASHCARD_WIDTH,
		Height: utils.GOODNOTES_STANDARD_FLASHCARD_HEIGHT,
	}

	gui := &NotesAnkifyGUI{
		window:         window,
		app:            notesankifyApp,
		log:            log,
		scanner:        scanner.New(log),
		ankiService:    anki.NewService(log),
		logFileName:    logFileName,
		dimensions:     dimensions,
		processingMode: ModeBoth, // Start with most strict mode
	}
	gui.setupUpdater()
	return gui
}

// checkDayStore keeps the day of the last successful update check in the
// app's preferences.
type checkDayStore struct{ prefs fyne.Preferences }

func (s checkDayStore) LastCheckDay() string { return s.prefs.String(prefLastCheckDay) }
func (s checkDayStore) SetLastCheckDay(day string) {
	s.prefs.SetString(prefLastCheckDay, day)
}

// setupUpdater builds the update manager. Every event it emits is handed
// to the UI goroutine.
func (gui *NotesAnkifyGUI) setupUpdater() {
	stageDir, err := updater.DefaultStageDir()
	if err != nil {
		gui.log.Info("No cache folder for updates, in-place updates disabled: %v", err)
	}
	opts := updater.Options{
		PublicKeys:     updater.ReleaseKeys(),
		StageDir:       stageDir,
		CurrentVersion: version.Version,
		AutoDownload: func() bool {
			return gui.app.Preferences().BoolWithFallback(prefAutoDownload, true)
		},
		Log: gui.log,
		OnEvent: func(e updater.Event) {
			fyne.Do(func() { gui.handleUpdateEvent(e) })
		},
	}
	if updater.SendsFirstFlags(updater.ManifestURL()) {
		opts.CheckDays = checkDayStore{prefs: gui.app.Preferences()}
	}
	m, err := updater.NewManager(opts)
	if err != nil {
		gui.log.Info("Automatic updates disabled: %v", err)
		return
	}
	gui.updates = m
}

func (gui *NotesAnkifyGUI) resetDimensions() {
	gui.dimensions = models.PageDimensions{
		Width:  utils.GOODNOTES_STANDARD_FLASHCARD_WIDTH,
		Height: utils.GOODNOTES_STANDARD_FLASHCARD_HEIGHT,
	}
	gui.widthEntry.SetText(fmt.Sprintf("%.2f", gui.dimensions.Width))
	gui.heightEntry.SetText(fmt.Sprintf("%.2f", gui.dimensions.Height))
}

func (gui *NotesAnkifyGUI) setupUI() {
	// Version
	mainMenu := fyne.NewMainMenu(
		fyne.NewMenu("Help",
			fyne.NewMenuItem("About", func() {
				dialog.ShowInformation(
					"About NotesAnkify",
					version.GetDetailedVersionInfo(),
					gui.window,
				)
			}),
		),
	)
	gui.window.SetMainMenu(mainMenu)

	// Directory selection
	gui.dirEntry = widget.NewEntry()
	gui.dirEntry.SetPlaceHolder("Select PDF Directory")

	browseDirBtn := widget.NewButton("Browse", gui.handleBrowse)
	browseDirBtn.Importance = widget.HighImportance

	dirContainer := container.NewBorder(nil, nil, nil, browseDirBtn, gui.dirEntry)

	// Root deck name
	gui.rootDeckEntry = widget.NewEntry()
	gui.rootDeckEntry.SetPlaceHolder("Root Deck Name (Optional)")
	gui.rootDeckEntry.SetText("NotesAnkify")

	// Processing mode selection
	gui.modeSelect = widget.NewSelect(
		[]string{
			"Pages with QUESTION/ANSWER Markers and Matching Dimensions",
			"Only Pages with QUESTION/ANSWER Markers",
			"Only Pages Matching Dimensions",
			"Process All Pages",
		},
		nil,
	)
	gui.modeSelect.SetSelected("Pages with QUESTION/ANSWER Markers and Matching Dimensions")

	gui.modeSelect.OnChanged = gui.handleModeChange

	// Dimension controls
	gui.widthEntry = widget.NewEntry()
	gui.heightEntry = widget.NewEntry()
	gui.resetDimensions() // Set default dimensions

	resetDimensionsBtn := widget.NewButton("Reset to Default", gui.resetDimensions)

	dimensionsForm := container.NewGridWithColumns(2,
		container.NewBorder(nil, nil, widget.NewLabel("Width:"), nil, gui.widthEntry),
		container.NewBorder(nil, nil, widget.NewLabel("Height:"), nil, gui.heightEntry),
	)

	gui.dimContainer = container.NewBorder(nil, nil, nil, resetDimensionsBtn,
		dimensionsForm)

	// Additional settings
	// Optional output directory
	gui.outputDirEntry = widget.NewEntry()
	gui.outputDirEntry.SetText(utils.GetDefaultOutputDir())
	gui.outputDirEntry.SetPlaceHolder("Output Directory (Optional - defaults to temporary directory)")
	browseOutputDirBtn := widget.NewButton("Browse", func() {
		gui.showFolderPicker(gui.outputDirEntry.Text, gui.outputDirEntry.SetText)
	})
	outputDirContainer := container.NewBorder(
		nil, nil, nil, browseOutputDirBtn,
		gui.outputDirEntry,
	)

	gui.verboseCheck = widget.NewCheck("Verbose Logging", func(checked bool) {
		gui.log.SetVerbose(checked)
	})
	gui.autoUpdateCheck = widget.NewCheck("Download updates automatically", func(checked bool) {
		gui.app.Preferences().SetBool(prefAutoDownload, checked)
	})
	gui.autoUpdateCheck.SetChecked(gui.app.Preferences().BoolWithFallback(prefAutoDownload, true))

	// Progress indicator
	gui.progress = widget.NewProgressBarInfinite()
	gui.progress.Hide()
	gui.status = widget.NewLabel("Ready to process files...")

	// Process button
	processBtn := widget.NewButton("Process and Send to Anki", gui.handleProcess)
	processBtn.Importance = widget.HighImportance

	// Create info sections
	pdfSourceInfo := gui.createInfoSection("PDF Source",
		"Select the directory containing your PDF files for processing into Anki flashcards.\n\n"+
			"The app will search through all subdirectories for PDF files. For example:\n\n"+
			"Notes Directory/\n"+
			"├── Math/\n"+
			"│     ├── Calculus/\n"+
			"│     │     └── notes.pdf\n"+
			"│     └── Algebra/\n"+
			"│           └── notes.pdf\n"+
			"├── Physics/\n"+
			"│     └── notes.pdf\n\n"+
			"All PDFs in these folders will be processed.",
		container.NewVBox(dirContainer))

	deckInfo := gui.createInfoSection("Root Deck",
		"Specify a root deck name to organize your flashcards.\n\n"+
			"For example, for the following directory structure:\n"+
			"Notes Directory/\n"+
			"├── Math/\n"+
			"│     └── Calculus/\n"+
			"│         └── notes.pdf\n\n"+
			"Anki deck structure With root deck 'MyStudies':\n"+
			"MyStudies\n"+
			"└── Math\n"+
			"    └── Calculus\n"+
			"        └── notes\n\n"+
			"Without root deck:\n"+
			"Math\n"+
			"└── Calculus\n"+
			"    └── notes\n\n"+
			"In both cases, nested directory structure is preserved.",
		container.NewVBox(gui.rootDeckEntry))

	processingInfoText := widget.NewRichTextFromMarkdown(
		"• **Pages with QUESTION/ANSWER Markers and Matching Dimensions**:\n\n" +
			"	The Flashcard page must have QUESTION/ANSWER markers and match given dimensions\n\n\n\n" +
			"• **Only Pages with QUESTION/ANSWER Markers**:\n\n" +
			"	The Flashcard page must have uppercase QUESTION/ANSWER text in the page\n\n\n\n" +
			"• **Only Pages Matching Dimensions**:\n\n " +
			"	The Flashcard page must match specified dimensions\n\n\n\n" +
			"• **Process All Pages**:\n\n " +
			"	Split every PDF page into two halves top->question bottom->answer",
	)
	processingInfoText.Wrapping = fyne.TextWrapWord

	processingInfo := gui.createInfoSection("Processing Mode",
		"Choose how to identify flashcards in your PDF files:",
		container.NewBorder(
			container.NewBorder(nil, nil, nil, nil, processingInfoText), container.NewVBox(gui.modeSelect, gui.dimContainer), nil, nil, nil),
	)

	settingsInfo := gui.createInfoSection("Additional Settings",
		"Enable verbose logging to see detailed processing information.",
		container.NewVBox(gui.verboseCheck, gui.autoUpdateCheck))
	outputDirInfo := gui.createInfoSection("Output Directory",
		"Optional: Specify where to save the processed flashcard images.\n"+
			"If not specified, a temporary directory will be used.\n"+
			"Useful for debugging or manual inspection of processed cards.",
		container.NewVBox(outputDirContainer))

	// Final window layout
	content := container.NewVBox(
		container.NewBorder(
			nil, nil, nil,
			gui.createHeader(),
			container.NewVBox(pdfSourceInfo, deckInfo, processingInfo)),
		container.NewBorder(nil, nil, nil,
			container.NewBorder(nil, nil, nil, nil, settingsInfo),
			container.NewBorder(nil, nil, nil, nil, outputDirInfo)),
		processBtn,
		gui.progress,
		gui.status,
	)

	scrollContainer := container.NewScroll(content)
	paddedContainer := container.NewPadded(scrollContainer)

	gui.window.SetContent(paddedContainer)

	gui.window.Resize(fyne.NewSize(700, 800))
	gui.window.SetFixedSize(false)

	// Initial state
	gui.handleModeChange(gui.modeSelect.Selected)
}

func (gui *NotesAnkifyGUI) createInfoSection(title, tooltip string, content fyne.CanvasObject) *widget.Card {
	infoBtn := widget.NewButtonWithIcon("", theme.InfoIcon(), nil)
	infoBtn.Importance = widget.LowImportance

	helpText := widget.NewRichTextWithText(tooltip)
	helpText.Wrapping = fyne.TextWrapWord

	txtBound := binding.NewString()
	txtBound.Set(tooltip)

	bottomBox := container.NewHBox(
		layout.NewSpacer(),
		widget.NewButtonWithIcon("copy content", theme.ContentCopyIcon(), func() {
			if content, err := txtBound.Get(); err == nil {
				gui.window.Clipboard().SetContent(content)
			}
		}),
	)

	helpContainer := container.NewBorder(nil, bottomBox, nil, nil, helpText)

	infoBtn.OnTapped = func() {
		d := dialog.NewCustom(
			title+" - Help",
			"Close",
			helpContainer,
			gui.window,
		)
		d.Resize(fyne.NewSize(500, 0))
		d.Show()
	}

	header := container.NewHBox(
		widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		infoBtn,
	)

	card := widget.NewCard(
		"",
		"",
		container.NewVBox(
			header,
			content,
		),
	)

	return card
}

func (gui *NotesAnkifyGUI) handleBrowse() {
	gui.showFolderPicker(gui.dirEntry.Text, gui.dirEntry.SetText)
}

// showFolderPicker opens the folder dialog starting in a directory the app
// controls instead of the user's home directory. Together with the quiet file
// repository installed at startup, this keeps macOS from showing a chain of
// folder privacy prompts before the dialog appears (issue #29). A prompt is
// only shown when the user actually enters a protected folder.
func (gui *NotesAnkifyGUI) showFolderPicker(current string, onChosen func(path string)) {
	picker := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, gui.window)
			return
		}
		if uri == nil {
			return
		}
		onChosen(uri.Path())
	}, gui.window)

	start, err := utils.BrowseStartDir(current)
	if err != nil {
		gui.log.Debug("Could not prepare folder picker start directory: %v", err)
	} else if lister, err := storage.ListerForURI(storage.NewFileURI(start)); err != nil {
		gui.log.Debug("Could not open folder picker start directory %s: %v", start, err)
	} else {
		picker.SetLocation(lister)
	}
	picker.Show()
}

func (gui *NotesAnkifyGUI) handleProcess() {
	if gui.dirEntry.Text == "" {
		dialog.ShowError(fmt.Errorf("please select a PDF directory"), gui.window)
		return
	}

	if gui.outputDirEntry.Text != "" {
		if err := os.MkdirAll(gui.outputDirEntry.Text, 0755); err != nil {
			dialog.ShowError(fmt.Errorf("failed to create output directory: %v", err), gui.window)
			return
		}
	}

	// Validate dimensions if needed
	if gui.processingMode == ModeOnlyDimensions || gui.processingMode == ModeBoth {
		width, err := strconv.ParseFloat(gui.widthEntry.Text, 64)
		if err != nil {
			dialog.ShowError(fmt.Errorf("invalid width value"), gui.window)
			return
		}
		height, err := strconv.ParseFloat(gui.heightEntry.Text, 64)
		if err != nil {
			dialog.ShowError(fmt.Errorf("invalid height value"), gui.window)
			return
		}
		if width <= 0 || height <= 0 {
			dialog.ShowError(fmt.Errorf("dimensions must be greater than 0"), gui.window)
			return
		}
		gui.dimensions.Width = width
		gui.dimensions.Height = height
	}

	// Check Anki connection
	if err := gui.ankiService.CheckConnection(); err != nil {
		dialog.ShowError(fmt.Errorf("Anki connection error: %v\nPlease make sure Anki is running and AnkiConnect is installed", err), gui.window)
		return
	}

	outputDir := gui.outputDirEntry.Text

	// Create processor configuration based on mode
	config := pdf.ProcessorConfig{
		TempDir:    filepath.Join(os.TempDir(), "notesankify-temp"),
		OutputDir:  outputDir,
		Dimensions: gui.dimensions,
		ProcessingOptions: pdf.ProcessingOptions{
			CheckDimensions: gui.processingMode == ModeOnlyDimensions || gui.processingMode == ModeBoth,
			CheckMarkers:    gui.processingMode == ModeOnlyMarkers || gui.processingMode == ModeBoth,
		},
		Logger: gui.log,
	}

	var err error
	gui.processor, err = pdf.NewProcessor(config)
	if err != nil {
		dialog.ShowError(fmt.Errorf("failed to initialize processor: %v", err), gui.window)
		return
	}

	gui.progress.Show()
	gui.updateStatus("Processing files...")

	gui.processing.Store(true)
	go gui.processFiles(gui.dirEntry.Text, gui.rootDeckEntry.Text)
}

// showError and updateStatus are called from the processing goroutine, so the
// widget updates are handed to the UI goroutine with fyne.Do.
func (gui *NotesAnkifyGUI) showError(message string) {
	fyne.Do(func() {
		notification := fyne.NewNotification("Error", message)
		fyne.CurrentApp().SendNotification(notification)
		gui.status.SetText("Error occurred during processing")
	})
}

func (gui *NotesAnkifyGUI) updateStatus(message string) {
	fyne.Do(func() {
		gui.status.SetText(message)
	})
}

func (gui *NotesAnkifyGUI) showCompletionDialog(report *anki.ProcessingReport) {
	gui.mutex.Lock()
	defer gui.mutex.Unlock()

	processingCompleteBanner := `
+------------------------------------------------------------------------------+
|                           PROCESSING COMPLETE                                |
+------------------------------------------------------------------------------+`

	skippedCardsBanner := `
+------------------------------------------------------------------------------+
|                            SKIPPED CARDS                                     |
+------------------------------------------------------------------------------+`

	gui.log.Info("\n%s\n", processingCompleteBanner)
	gui.log.Info("- Total PDFs processed: %d", report.ProcessedPDFs)
	gui.log.Info("- Total flashcards found: %d", report.TotalFlashcards)
	gui.log.Info("- Cards Added: %d", report.AddedCount)
	gui.log.Info("- Cards Skipped: %d", report.SkippedCount)
	gui.log.Info("- Time Taken: %v", report.TimeTaken())
	gui.log.Info("- Output directory: %s", gui.outputDirEntry.Text)

	gui.log.Info("- Log file saved to: %s\n\n\n\n\n\n", gui.logFileName)

	// If there were skipped cards, log them too
	if report.SkippedCount > 0 {
		gui.log.Info("\n%s\n", skippedCardsBanner)
		for _, card := range report.SkippedCards {
			gui.log.Info("- %s (Page %d, Hash:%s)",
				card.DeckName,
				card.PageNumber,
				card.Hash)
		}
	}

	message := fmt.Sprintf(
		"Processing Complete!\n\n"+
			"PDFs Processed: %d\n"+
			"Total Flashcards: %d\n"+
			"Cards Added: %d\n"+
			"Cards Skipped: %d\n"+
			"Time Taken: %v\n"+
			"Output directory: %s\n\n"+
			"Log file saved to: %s",
		report.ProcessedPDFs,
		report.TotalFlashcards,
		report.AddedCount,
		report.SkippedCount,
		report.TimeTaken(),
		gui.outputDirEntry.Text,
		gui.logFileName,
	)

	txtBound := binding.NewString()
	txtBound.Set(message)

	messageLabel := widget.NewLabel(message)

	buttonContainer := container.NewHBox(
		widget.NewButton("Open Log File", func() {
			// Open log file in default text editor
			var cmd *exec.Cmd
			switch runtime.GOOS {
			case "windows":
				cmd = exec.Command("cmd", "/c", "start", gui.logFileName)
			case "darwin":
				cmd = exec.Command("open", gui.logFileName)
			default: // Linux and other Unix-like systems
				cmd = exec.Command("xdg-open", gui.logFileName)
			}
			if err := cmd.Run(); err != nil {
				dialog.ShowError(fmt.Errorf("failed to open log file: %v", err), gui.window)
			}
		}),
		layout.NewSpacer(),
		widget.NewButtonWithIcon("Copy Details", theme.ContentCopyIcon(), func() {
			if content, err := txtBound.Get(); err == nil {
				gui.window.Clipboard().SetContent(content)
			}
		}),
	)

	content := container.NewVBox(
		messageLabel,
		buttonContainer,
	)

	customDialog := dialog.NewCustom("Processing Complete", "Close", content, gui.window)
	customDialog.Resize(fyne.NewSize(500, 0))
	customDialog.Show()
	gui.status.SetText("Ready to process files...")
}

func setupLogging() (*logger.Logger, string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, "", fmt.Errorf("failed to get home directory: %w", err)
	}

	logsDir := filepath.Join(homeDir, "notesankify-logs")
	if err := os.MkdirAll(logsDir, 0755); err != nil {
		return nil, "", fmt.Errorf("failed to create logs directory: %w", err)
	}

	timestamp := time.Now().Format("2006-01-02_15-04-05")
	logFileName := filepath.Join(logsDir, fmt.Sprintf("notesankify_%s.log", timestamp))

	absLogPath, err := filepath.Abs(logFileName)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get absolute path: %w", err)
	}

	logFile, err := os.Create(absLogPath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create log file: %w", err)
	}

	multiWriter := io.MultiWriter(os.Stdout, logFile)
	log := logger.New(
		logger.WithPrefix("[notesankify-gui] "),
		logger.WithOutput(multiWriter),
	)

	return log, absLogPath, nil
}

func (gui *NotesAnkifyGUI) handleModeChange(selected string) {
	switch selected {
	case "Pages with QUESTION/ANSWER Markers and Matching Dimensions":
		gui.processingMode = ModeBoth
		gui.dimContainer.Show()
	case "Only Pages with QUESTION/ANSWER Markers":
		gui.processingMode = ModeOnlyMarkers
		gui.dimContainer.Hide()
	case "Only Pages Matching Dimensions":
		gui.processingMode = ModeOnlyDimensions
		gui.dimContainer.Show()
	case "Process All Pages":
		gui.processingMode = ModeProcessAll
		gui.dimContainer.Hide()
	}
}

func (gui *NotesAnkifyGUI) processFiles(sourceDir, rootDeck string) {
	defer fyne.Do(func() {
		gui.progress.Hide()
		gui.processing.Store(false)
		if gui.pendingReady != nil {
			gui.showReadyDialog(gui.pendingReady)
		}
	})

	report := &anki.ProcessingReport{
		StartTime: time.Now(),
	}

	pdfs, err := gui.scanner.FindPDFs(context.Background(), sourceDir)
	if err != nil {
		gui.showError(fmt.Sprintf("Error finding PDFs: %v", err))
		return
	}

	gui.updateStatus(fmt.Sprintf("Found %d PDFs to process", len(pdfs)))

	for _, pdf := range pdfs {
		report.ProcessedPDFs++
		gui.updateStatus(fmt.Sprintf("Processing: %s", pdf.RelativePath))

		stats, err := gui.processor.ProcessPDF(context.Background(), pdf.AbsolutePath)
		if err != nil {
			gui.showError(fmt.Sprintf("Error processing %s: %v", pdf.RelativePath, err))
			continue
		}

		if stats.FlashcardCount > 0 {
			deckName := anki.GetDeckNameFromPath(rootDeck, pdf.RelativePath)
			report.TotalFlashcards += stats.FlashcardCount

			if err := gui.ankiService.CreateDeck(deckName); err != nil {
				gui.showError(fmt.Sprintf("Error creating deck %s: %v", deckName, err))
				continue
			}

			if err := gui.ankiService.AddAllFlashcards(deckName, stats.ImagePairs, stats.PageNumbers, report); err != nil {
				gui.showError(fmt.Sprintf("Error adding flashcards to deck %s: %v", deckName, err))
				continue
			}
		}
	}

	report.EndTime = time.Now()
	fyne.Do(func() {
		gui.showCompletionDialog(report)
	})
}

func (gui *NotesAnkifyGUI) createHeader() fyne.CanvasObject {
	appIcon := canvas.NewImageFromResource(bundle.ResourceIcon256Png)
	appIcon.FillMode = canvas.ImageFillOriginal

	titleLabel := widget.NewLabelWithStyle(
		"NotesAnkify",
		fyne.TextAlignCenter,
		fyne.TextStyle{Bold: true},
	)

	versionLabel := widget.NewLabelWithStyle(
		"Version: "+version.Version,
		fyne.TextAlignCenter,
		fyne.TextStyle{Italic: true},
	)

	commitLabel := widget.NewLabelWithStyle(
		"CommitSHA: "+version.CommitSHA,
		fyne.TextAlignCenter,
		fyne.TextStyle{Italic: true},
	)

	textContainer := container.NewVBox(
		titleLabel,
		versionLabel,
		commitLabel,
	)

	supportButton := widget.NewButton("Buy Me a Coffee ☕", func() {
		if u, err := url.Parse("https://notesankify.com/support"); err == nil {
			fyne.CurrentApp().OpenURL(u)
		}
	})
	supportButton.Importance = widget.MediumImportance

	docsButton := widget.NewButton("Read the Docs!", func() {
		if u, err := url.Parse("https://notesankify.com/docs"); err == nil {
			fyne.CurrentApp().OpenURL(u)
		}
	})
	docsButton.Importance = widget.MediumImportance

	docsAndSupportContainer := container.NewBorder(nil, docsButton, nil, nil, supportButton)

	detailsContainer := container.NewBorder(nil, docsAndSupportContainer, nil, nil, textContainer)

	header := container.NewBorder(nil, detailsContainer, nil, nil, appIcon)

	return container.NewCenter(
		container.NewPadded(header),
	)
}
func (gui *NotesAnkifyGUI) startUpdateChecker() {
	// Check immediately on startup
	go func() {
		time.Sleep(5 * time.Second) // Wait a bit after startup
		gui.checkForUpdates()
	}()

	// Then check periodically
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			gui.checkForUpdates()
		}
	}()
}

func (gui *NotesAnkifyGUI) checkForUpdates() {
	if gui.updates == nil {
		return
	}
	gui.updates.Check(context.Background())
}

// handleUpdateEvent runs on the UI goroutine.
func (gui *NotesAnkifyGUI) handleUpdateEvent(e updater.Event) {
	switch e.State {
	case updater.StateLinkOnly, updater.StateFailed:
		if e.Info != nil {
			gui.showUpdateDialog(e.Info, e.Reason)
		}
	case updater.StateReady:
		if gui.processing.Load() {
			gui.pendingReady = e.Ready
			return
		}
		gui.showReadyDialog(e.Ready)
	}
}

// showUpdateDialog is the link-only dialog: the user downloads by hand.
func (gui *NotesAnkifyGUI) showUpdateDialog(info *updater.UpdateInfo, reason string) {
	message := fmt.Sprintf(
		"A new version of NotesAnkify is available!\n\n"+
			"Current version: %s\n"+
			"Latest version: %s\n\n"+
			"%s",
		info.CurrentVersion,
		info.LatestVersion,
		info.UpdateMessage,
	)
	if reason != "" {
		message += "\n\n" + reason
	}
	if info.ForceUpdate {
		message = "This update is required. Please update to continue using NotesAnkify.\n\n" + message
	}

	content := container.NewVBox(
		widget.NewRichTextFromMarkdown(message),
		container.NewHBox(
			widget.NewButton("Download Update", func() {
				gui.openBrowser(info.DownloadURL)
			}),
		),
	)

	var d dialog.Dialog
	if info.ForceUpdate {
		d = dialog.NewCustomWithoutButtons("Required Update Available", content, gui.window)
	} else {
		d = dialog.NewCustom("Update Available", "Later", content, gui.window)
	}
	d.Resize(fyne.NewSize(500, 300))
	d.Show()
}

// showReadyDialog offers a staged, verified update.
func (gui *NotesAnkifyGUI) showReadyDialog(ready *updater.ReadyUpdate) {
	gui.pendingReady = nil
	message := fmt.Sprintf("NotesAnkify %s is ready to install.\n\n%s",
		strings.TrimPrefix(ready.Version, "v"), ready.Message)
	content := widget.NewRichTextFromMarkdown(message)

	if ready.ForceUpdate {
		d := dialog.NewCustom("Update required", "Restart now", content, gui.window)
		d.SetOnClosed(gui.applyUpdate)
		d.Resize(fyne.NewSize(500, 240))
		d.Show()
		return
	}
	d := dialog.NewCustomConfirm("Update ready", "Restart now", "Later", content, func(install bool) {
		if install {
			gui.applyUpdate()
		}
	}, gui.window)
	d.Resize(fyne.NewSize(500, 240))
	d.Show()
}

// applyUpdate installs the staged update off the UI goroutine and quits
// once the new build has been started.
func (gui *NotesAnkifyGUI) applyUpdate() {
	if gui.updates == nil {
		return
	}
	gui.status.SetText("Installing update...")
	go func() {
		err := gui.updates.Apply(context.Background())
		fyne.Do(func() {
			if err != nil && !errors.Is(err, updater.ErrRelaunch) {
				gui.status.SetText("Ready to process files...")
				dialog.ShowError(fmt.Errorf("the update could not be installed: %v", err), gui.window)
				return
			}
			if err != nil {
				gui.log.Info("%v", err)
			}
			gui.app.Quit()
		})
	}()
}

func (gui *NotesAnkifyGUI) openBrowser(url string) {
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("cmd", "/c", "start", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	default:
		err = exec.Command("xdg-open", url).Start()
	}

	if err != nil {
		dialog.ShowError(fmt.Errorf("Failed to open download page: %v", err), gui.window)
	}
}

func (gui *NotesAnkifyGUI) Run() {
	gui.setupUI()
	gui.window.ShowAndRun()
}

func main() {
	gui := NewNotesAnkifyGUI()
	gui.startUpdateChecker()
	gui.Run()
}
