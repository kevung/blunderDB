// Package gui is the Wails desktop application: the bound App struct the
// frontend calls through wailsjs, and Run (run.go), the bootstrap. Host
// capabilities (clipboard, fonts, config dir) are detected, never assumed
// (ADR-0004). Restart `wails dev` after adding or renaming a bound method.
package gui

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/document"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kevung/blunderdb/internal/applog"
	"github.com/kevung/blunderdb/pkg/blunderdb/database"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/training"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/jobs"
)

// App struct
type App struct {
	// sync is the synchronisation with a remote library (sync.go).
	sync syncState
	ctx  context.Context
	// db is used only by jobs that need both the database and Wails events
	// (the gammonNet batch); other App methods stay database-free.
	db *database.Database
	// assets is the embedded frontend, where the compressed help bundles live (HelpBundle).
	assets fs.FS
	// emitHook, when set, receives the background jobs' events in place of
	// Wails: a test has no window to listen on. Atomic because a test sets
	// it while a queued batch may already be emitting.
	emitHook atomic.Pointer[func(name string, payload ...any)]
	// rolloutClaimHook, when set, runs between a batch rollout's check of
	// the group on screen and its registration: a test's window for a
	// concurrent switch.
	rolloutClaimHook func()

	// assistRun is the decoding of a transcription's video.
	assistRun assistRun
	// gnEvalMu/gnEvalCancel govern the Eval panel's at-rest search
	// (gammonnet_eval.go); gnLivePool is its shared evaluator.
	gnEvalMu     sync.Mutex
	gnEvalCancel context.CancelFunc
	// gnEvalSeq names the search gnEvalCancel belongs to, so a finishing
	// search clears only its own.
	gnEvalSeq uint64
	// gnRestSeq, gnRollMapSeq and gnScoreMapSeq name the search the panel's
	// at-rest evaluation and each map last started, so each Cancel stops its
	// own search and never another that took the slot since. Guarded by
	// gnEvalMu.
	gnRestSeq     uint64
	gnRollMapSeq  uint64
	gnScoreMapSeq uint64
	gnLivePool    evalLivePool
	// gnPrefetch computes the roll maps one roll below the one on screen
	// (gammonnet_maps.go); built on first use.
	gnPrefetchOnce sync.Once
	gnPrefetch     *gammonnet.Prefetcher

	// gnBatchMu/gnBatchCancel: the same for the batch (gammonnet_batch.go).
	gnBatchMu     sync.Mutex
	gnBatchCancel context.CancelFunc
	// gnBatchDone is closed once the batch has actually stopped (nil when
	// none runs): a cancelled batch still writes its in-flight results, so
	// shutdown must wait on it before closing the database.
	gnBatchDone chan struct{}
	// gnBatchGroup is the library group the batch in flight analyses, 0 when none.
	gnBatchGroup int
	// analyses is what the analysis tasks listed work on and did (analyses.go).
	analyses analysisRuns
	// interrupted is the folder of the analyses a closing cut short.
	interrupted analysisLog
	// counts are the scopes the launch dialog is reading.
	counts scopeReads
	// closing is set once shutdown has stopped the jobs.
	closing atomic.Bool

	// roMu/roCancel/roDone: the rollout of one position (rollout.go), the
	// same single-in-flight bookkeeping as the batch; a stored rollout
	// writes the database, so shutdown waits on roDone too.
	// roStatus is what RolloutStatus reports. roMu is taken before
	// gnBatchMu when both are held: the two batches exclude each other.
	roMu     sync.Mutex
	roCancel context.CancelFunc
	roDone   chan struct{}
	roStatus RolloutStatus
	// roSeq numbers the jobs, so the GUI can tell a late event of a cancelled
	// job from the one now running.
	roSeq int64

	// trainingGen is built once, lazily (it costs megabytes); trainingErr
	// keeps why it failed so later questions refuse by name.
	trainingOnce sync.Once
	trainingGen  *training.Generator
	trainingErr  error

	// startupFilePath is the database the OS passed on the command line (file
	// association), set by run.go; empty on an ordinary launch.
	startupFilePath string

	// folderWatch is the watched folder's loop (watch.go).
	folderWatch folderWatch

	// mcp is the MCP server served on localhost (mcphost.go); assistant the
	// in-app assistant, a client of the same tools (assistant.go).
	mcp       mcpHost
	display   displayHost
	media     mediaHost
	assistant assistantState

	// libs are the libraries open in other groups (libraries.go).
	libs libraryGroups
	// imports are the imports running on borrowed handles (import_files.go).
	imports backgroundImports
	// jobs lists every durable task and queues those that write a library
	// one at a time (jobs.go, ADR-0115).
	jobs *jobs.Registry
	// paneCopy is the session's history of position copies between
	// libraries that can be taken back (CopyPositionToGroup).
	paneCopy paneCopies
}

// blunderCountReadyEvent tells the status bar that a background recount has
// filled the blunder count cache: its counter can read the number again.
const blunderCountReadyEvent = "library:blunder-count-ready"

// NewApp creates a new App application struct.
func NewApp(db *database.Database) *App {
	a := &App{db: db}
	a.jobs = jobs.New(func(name string, payload any) {
		if removed, ok := payload.(map[string]int64); ok && name == jobs.EventRemoved {
			a.analyses.forget(removed["id"])
		}
		a.emitBatch(name, payload)
	})
	a.imports.reg = a.jobs
	a.mcp.engine.db = db
	a.display.engine.db = db
	if db != nil {
		// Opening, creating or closing a file stops the jobs writing the
		// current one first; past the grace, the Database refuses their
		// late writes (ErrDatabaseChanged).
		// At shutdown the jobs were already stopped and waited for: the
		// database's Close must not pay the grace a second time.
		db.SetBeforeSwitch(func() {
			// A switch between library groups moves no job: each runs on a
			// handle borrowed from its own library (libraries.go).
			if a.closing.Load() || a.libs.exchanging.Load() {
				return
			}
			a.stopGroupJobs(a.shownGroup(), shutdownJobGrace)
			a.stopDisplayForSwitch()
		})
		database.SetOpenGuard(db, a.refuseHeldLibrary)
		database.SetMatchStatsFillReport(db, a.matchStatsFillReport())
		database.SetTaskTracker(db, a.trackDirectTask)
		database.SetDocumentProgress(db, func(p document.Progress) { a.emitBatch(documentProgressEvent, p) })
		database.SetDocumentLive(db, func(releve string) { a.emitBatch(documentLiveEvent, releve) })
		database.SetBlunderCountReady(db, func() {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, blunderCountReadyEvent)
			}
		})
	}
	return a
}

func (a *App) SaveDatabaseDialog() (string, error) {
	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:                "New Database File",
		Filters:              []runtime.FileFilter{{DisplayName: "Database Files (*.db)", Pattern: "*.db"}},
		CanCreateDirectories: true,
	})
	if err != nil || filePath == "" {
		return filePath, err
	}
	return newLibraryPath(filePath)
}

// newLibraryPath gives the name chosen in the dialog its .db suffix. The
// dialog asked before replacing the file it was given, not the one the suffix
// names: an existing file there is refused, since creating erases it.
func newLibraryPath(chosen string) (string, error) {
	if strings.HasSuffix(strings.ToLower(chosen), ".db") {
		return chosen, nil
	}
	path := chosen + ".db"
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("new library file exists: %q", path)
	}
	return path, nil
}

func (a *App) OpenDatabaseDialog() (string, error) {
	// Also list password-protected copies, which are blunderDB databases too.
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open Database File",
		Filters: []runtime.FileFilter{
			{DisplayName: "blunderDB databases (*.db, *.dbx)", Pattern: "*.db;*.dbx"},
			{DisplayName: "Database Files (*.db)", Pattern: "*.db"},
			{DisplayName: "Protected copies (*.dbx)", Pattern: "*.dbx"},
		},
	})
}

// OpenImportDatabaseDialog picks a library to merge; a protected copy is one
// too, unlocked by its password before the merge reads it.
func (a *App) OpenImportDatabaseDialog() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import Database File",
		Filters: []runtime.FileFilter{
			{DisplayName: "blunderDB databases (*.db, *.dbx)", Pattern: "*.db;*.dbx"},
			{DisplayName: "Database Files (*.db)", Pattern: "*.db"},
			{DisplayName: "Protected copies (*.dbx)", Pattern: "*.dbx"},
		},
	})
}

func (a *App) OpenExportDatabaseDialog() (string, error) {
	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:                "Export Database File",
		Filters:              []runtime.FileFilter{{DisplayName: "Database Files (*.db)", Pattern: "*.db"}},
		CanCreateDirectories: true,
	})
	if err != nil || filePath == "" {
		return filePath, err
	}
	// Ensure .db extension is present
	if !strings.HasSuffix(strings.ToLower(filePath), ".db") {
		filePath += ".db"
	}
	return filePath, nil
}

// OpenExportMatDialog opens a save dialog pre-filled with defaultName
// (Database.SuggestMatFilename), ensures a .mat extension, "" on cancel.
func (a *App) OpenExportMatDialog(defaultName string) (string, error) {
	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:                "Export Match (.mat)",
		DefaultFilename:      defaultName,
		Filters:              []runtime.FileFilter{{DisplayName: "Jellyfish Match Files (*.mat)", Pattern: "*.mat"}},
		CanCreateDirectories: true,
	})
	if err != nil || filePath == "" {
		return filePath, err
	}
	if !strings.HasSuffix(strings.ToLower(filePath), ".mat") {
		filePath += ".mat"
	}
	return filePath, nil
}

// OpenExportApkgDialog opens a save dialog pre-filled with defaultName,
// ensures a .apkg extension, "" on cancel.
func (a *App) OpenExportApkgDialog(defaultName string) (string, error) {
	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:                "Export Anki package (.apkg)",
		DefaultFilename:      defaultName,
		Filters:              []runtime.FileFilter{{DisplayName: "Anki packages (*.apkg)", Pattern: "*.apkg"}},
		CanCreateDirectories: true,
	})
	if err != nil || filePath == "" {
		return filePath, err
	}
	if !strings.HasSuffix(strings.ToLower(filePath), ".apkg") {
		filePath += ".apkg"
	}
	return filePath, nil
}

// deletableExtensions is DeleteFile's allow-list: both of blunderDB's own
// database file shapes, never an arbitrary suffix.
var deletableExtensions = map[string]bool{".db": true, ".dbx": true}

// DeleteFile removes a database file the frontend created and abandoned. It
// requires an absolute path (the cwd is not the caller's) and a regular file.
func (a *App) DeleteFile(filePath string) error {
	ext := strings.ToLower(filepath.Ext(filePath))
	if !deletableExtensions[ext] {
		return newGUIError(CodeInvalid, "only .db or .dbx files can be deleted")
	}
	if !filepath.IsAbs(filePath) {
		return newGUIError(CodeInvalid, "path must be absolute")
	}
	info, err := os.Lstat(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return newGUIError(CodeNotFound, "file not found: "+filePath)
		}
		return newGUIError(CodeInternal, err.Error())
	}
	if !info.Mode().IsRegular() {
		return newGUIError(CodeInvalid, "not a regular file: "+filePath)
	}
	if err := os.Remove(filePath); err != nil {
		return newGUIError(CodeInternal, err.Error())
	}
	return nil
}

// maxReadFileBytes bounds ReadFileContent, which loads the file into one JS
// string: a huge file would stall or crash the webview.
const maxReadFileBytes = 64 << 20

// FileDialogResponse is what ReadFileContent returns; Cancelled tells a
// dismissed dialog apart from an I/O error.
type FileDialogResponse struct {
	FilePath  string `json:"file_path"`
	Content   string `json:"content"`
	Error     string `json:"error,omitempty"`     // Optional field to capture any errors
	Cancelled bool   `json:"cancelled,omitempty"` // true when the user dismissed the dialog with no selection
}

// readFileCapped reads path into a FileDialogResponse, refusing anything
// over maxReadFileBytes rather than loading it.
func readFileCapped(filePath string) (*FileDialogResponse, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return &FileDialogResponse{FilePath: filePath, Error: err.Error()}, newGUIError(CodeNotFound, err.Error())
	}
	if info.Size() > maxReadFileBytes {
		msg := fmt.Sprintf("file too large (%.1f MiB, max %.0f MiB)", float64(info.Size())/(1<<20), float64(maxReadFileBytes)/(1<<20))
		return &FileDialogResponse{FilePath: filePath, Error: msg}, newGUIError(CodeInvalid, msg)
	}
	content, err := os.ReadFile(filePath)
	if err != nil {
		return &FileDialogResponse{FilePath: filePath, Error: err.Error()}, newGUIError(CodeInternal, err.Error())
	}
	return &FileDialogResponse{
		FilePath: filePath,
		Content:  string(content),
	}, nil
}

// OpenPaperArchiveDialog opens a multi-file selection dialog for paper
// archives: the exported page, or scans and photographs of its sheets.
// Images go here rather than through OpenPositionFilesDialog, where a PNG is
// a board screenshot to capture.
func (a *App) OpenPaperArchiveDialog() ([]string, error) {
	return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import a Paper Archive",
		Filters: []runtime.FileFilter{
			{DisplayName: "Paper archive (*.pdf, *.html, *.png, *.jpg)", Pattern: "*.pdf;*.html;*.htm;*.png;*.jpg;*.jpeg"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
}

// OpenDocumentDialog asks for a document to import: a PDF, a written
// document (DOCX, ODT, EPUB, HTML; a Word 97-2003 .doc, refused with what to
// save it as), a page image, the Relevé already read from one, or a sheet
// blunderDB printed (HTML or PDF), which goes to the paper archive import.
func (a *App) OpenDocumentDialog() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import a Document",
		Filters: []runtime.FileFilter{
			{DisplayName: "Document (*.pdf, *.docx, *.odt, *.epub, *.html, *.doc, *.png, *.jpg, *.json)", Pattern: "*.pdf;*.docx;*.odt;*.epub;*.html;*.htm;*.xhtml;*.doc;*.png;*.jpg;*.jpeg;*.jp2;*.j2k;*.json"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
}

// OpenPositionFilesDialog opens a multi-file selection dialog for position and match files.
func (a *App) OpenPositionFilesDialog() ([]string, error) {
	return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import Position or Match Files",
		Filters: []runtime.FileFilter{
			{DisplayName: "All Supported Files (*.txt, *.xg, *.xgp, *.sgf, *.mat, *.bgf, *.ogxm, *.pdf, *.docx, *.odt, *.epub, *.html, *.png, *.jpg)", Pattern: "*.txt;*.xg;*.xgp;*.sgf;*.mat;*.bgf;*.ogxm;*.pdf;*.docx;*.odt;*.epub;*.html;*.htm;*.xhtml;*.doc;*.png;*.jpg;*.jpeg"},
			{DisplayName: "Position Files (*.txt)", Pattern: "*.txt"},
			{DisplayName: "XG Match Files (*.xg)", Pattern: "*.xg"},
			{DisplayName: "XG Position Files (*.xgp)", Pattern: "*.xgp"},
			{DisplayName: "GnuBG Match Files (*.sgf)", Pattern: "*.sgf"},
			{DisplayName: "Jellyfish Match Files (*.mat)", Pattern: "*.mat"},
			{DisplayName: "BGBlitz Match Files (*.bgf)", Pattern: "*.bgf"},
			{DisplayName: "HedgeHog Match Files (*.ogxm)", Pattern: "*.ogxm"},
			{DisplayName: "PDF: printed sheets, position books (*.pdf)", Pattern: "*.pdf"},
			{DisplayName: "Written documents (*.docx, *.odt, *.epub, *.html, *.doc)", Pattern: "*.docx;*.odt;*.epub;*.html;*.htm;*.xhtml;*.doc"},
			{DisplayName: "Board Screenshots (*.png, *.jpg)", Pattern: "*.png;*.jpg;*.jpeg;*.gif"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
}

// OpenPositionFolderDialog opens a directory selection dialog for importing all files within.
func (a *App) OpenPositionFolderDialog() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Folder to Import",
	})
}

// OpenSyncFolderDialog asks for the folder an incremental export goes to — the one
// another machine watches (ADR-0096). The title comes from the interface, in the
// user's language.
func (a *App) OpenSyncFolderDialog(title string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                title,
		CanCreateDirectories: true,
	})
}

// OpenDirectionOutputDialog asks for the folder the tournament display page
// is written into. Chosen once per Direction and remembered; after that the
// display refreshes without a gesture.
func (a *App) OpenDirectionOutputDialog() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Tournament Display Folder",
	})
}

// IsDirectory returns true if the given path is a directory.
func (a *App) IsDirectory(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// PathExists reports whether path resolves on disk now. It decides nothing:
// the caller tells a gone path from a transient open failure.
func (a *App) PathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// CollectImportableFiles recursively walks dirPath and returns all supported position/match files.
func (a *App) CollectImportableFiles(dirPath string) ([]string, error) {
	var files []string
	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // skip files/dirs we can't access
		}
		if info.IsDir() {
			return nil
		}
		if ingest.IsImportableFile(path) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to walk directory: %w", err)
	}
	return files, nil
}

// ReadFileContent reads and returns the content of a file as a string,
// refusing anything over maxReadFileBytes.
func (a *App) ReadFileContent(filePath string) (*FileDialogResponse, error) {
	return readFileCapped(filePath)
}

func (a *App) ShowAlert(message string) {
	_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
		Type:    runtime.InfoDialog,
		Title:   "Alert",
		Message: message,
	})
}

// ShowQuestionDialog displays a question dialog with custom buttons and returns which button was clicked.
func (a *App) ShowQuestionDialog(title, message string, buttons []string, defaultButton string) (string, error) {
	return runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         title,
		Message:       message,
		Buttons:       buttons,
		DefaultButton: defaultButton,
	})
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// A display page a gesture could not rewrite reaches the status bar: the gesture stands,
	// but the wall would stay stale without the director knowing.
	if a.db != nil {
		database.OnDirectionPageWarning(a.db, func(w database.PageWarning) {
			runtime.EventsEmit(a.ctx, directionPageWarningEvent, w)
		})
	}
	go a.watchJobCores(ctx)
	// Generate the missing bearoff tables silently in the background
	// (ADR-0027; about six seconds of one core on first launch).
	a.EnsureBearoffTables()
}

// directionPageWarningEvent carries a database.PageWarning to the frontend.
const directionPageWarningEvent = "direction:page-warning"

// StartupFilePath returns the database file the OS passed on the command
// line, or "" on an ordinary launch.
func (a *App) StartupFilePath() string {
	return a.startupFilePath
}

// OpenLogsFolder opens applog.Dir() in the file manager, creating it if
// needed.
func (a *App) OpenLogsFolder() error {
	dir := applog.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return newGUIError(CodeInternal, err.Error())
	}
	if err := openFolder(dir); err != nil {
		return newGUIError(CodeInternal, err.Error())
	}
	return nil
}

// ReadLogTail returns the last lines of the log file, oldest first; a missing
// file (nothing logged yet) returns nothing, not an error.
func (a *App) ReadLogTail(lines int) ([]string, error) {
	out, err := applog.TailLines(lines)
	if err != nil {
		return nil, newGUIError(CodeInternal, err.Error())
	}
	return out, nil
}

// openFolder opens dir in the platform's file manager, passing dir as an
// argument, never through a shell.
func openFolder(dir string) error {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Run()
}

// openFile opens path with the platform's default handler, passing it as an
// argument, never through a shell. A variable so tests can observe it.
var openFile = func(path string) error {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		return shellOpen(path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reaped in the background so the launcher leaves no zombie; a failing
	// handler is only visible here, the call has returned by then.
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Printf("open %s: %v", path, err)
		}
	}()
	return nil
}

// OpenLocalPage opens a generated page — an .html file written by the
// Direction, or a printed sheet's .pdf — in the default browser or viewer.
// The runtime's BrowserOpenURL refuses the file scheme, so this is the only
// way such a page reaches the screen; it accepts nothing but an existing
// .html or .pdf file, so the webview cannot make it launch an arbitrary
// document.
func (a *App) OpenLocalPage(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".html" && ext != ".htm" && ext != ".pdf" {
		return newGUIError(CodeInvalid, "not an HTML page or a PDF: "+path)
	}
	if !filepath.IsAbs(path) {
		return newGUIError(CodeInvalid, "page path must be absolute: "+path)
	}
	// Lstat, not Stat: a link could point the handler at any document.
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return newGUIError(CodeNotFound, "page not found: "+path)
	}
	if err := openFile(path); err != nil {
		return newGUIError(CodeInternal, err.Error())
	}
	return nil
}

// CopyImageToClipboard copies a base64 PNG to the clipboard, the fallback
// after the WebView's own write (ADR-0004). If no clipboard works it saves the
// PNG and returns its path ("" = clipboard reached); it errors only when even
// that fails.
func (a *App) CopyImageToClipboard(base64Data string) (string, error) {
	pngData, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64 data: %w", err)
	}

	switch goruntime.GOOS {
	case "linux":
		return copyImageLinux(pngData)

	case "darwin":
		// The path travels as an environment variable, never interpolated
		// into the script (a `"` or backslash would break it).
		if err := copyImageViaTempFile(pngData, func(path string) *exec.Cmd {
			cmd := exec.Command("osascript", "-e",
				`set the clipboard to (read (POSIX file (system attribute "BLUNDERDB_CLIPBOARD_PATH")) as «class PNGf»)`)
			cmd.Env = append(os.Environ(), "BLUNDERDB_CLIPBOARD_PATH="+path)
			return cmd
		}); err != nil {
			return saveImageFallback(pngData)
		}
		return "", nil

	case "windows":
		// As on darwin: the path travels as an environment variable.
		if err := copyImageViaTempFile(pngData, func(path string) *exec.Cmd {
			cmd := exec.Command("powershell", "-NoProfile", "-Command",
				`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Clipboard]::SetImage([System.Drawing.Image]::FromFile($env:BLUNDERDB_CLIPBOARD_PATH))`)
			cmd.Env = append(os.Environ(), "BLUNDERDB_CLIPBOARD_PATH="+path)
			return cmd
		}); err != nil {
			return saveImageFallback(pngData)
		}
		return "", nil

	default:
		return saveImageFallback(pngData)
	}
}

// copyImageViaTempFile writes the PNG to a temp file and runs the command built
// by buildCmd against it (macOS/Windows clipboard tools read from a file path).
func copyImageViaTempFile(pngData []byte, buildCmd func(path string) *exec.Cmd) error {
	tmpFile, err := os.CreateTemp("", "blunderdb-clipboard-*.png")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())
	if _, err := tmpFile.Write(pngData); err != nil {
		tmpFile.Close()
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()
	if err := buildCmd(tmpFile.Name()).Run(); err != nil {
		return fmt.Errorf("clipboard command failed: %w", err)
	}
	return nil
}

// OpenMETDialog picks a gnubg match equity table (.xml) to import.
func (a *App) OpenMETDialog() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Import Match Equity Table",
		Filters: []runtime.FileFilter{{DisplayName: "gnubg match equity tables (*.xml)", Pattern: "*.xml"}},
	})
}
