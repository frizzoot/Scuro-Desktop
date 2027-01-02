// Scuro Desktop reads and manages Scuro on this computer, in WSL and on other
// Linux hosts through its public CLI.
package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
	"github.com/frizzoot/Scuro-Desktop/internal/scuro"
	"github.com/frizzoot/Scuro-Desktop/internal/window"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	dialog "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

// icon is for the window on Linux, and for About on a Mac. Windows reads it from the
// .syso file, which the build adds to the program.
//
//go:embed icon/icon.png
var icon []byte

// Desktop is the complete set of operations exposed to the webview. Each one
// is a fixed Scuro operation. The session validates every argument.
type Desktop struct {
	leaving atomic.Bool  // the user confirmed, or nothing ends with the window
	asked   atomic.Int64 // when the page got a question that it did not take, or 0
	session *scuro.Session
	window  context.Context

	// place is where the window was the last time, or nil.
	place *preferences.Window
	file  preferences.WindowFile
}

func (d *Desktop) Overview() scuro.Overview  { return d.session.Overview() }
func (d *Desktop) Waking(refs []string) bool { return d.session.Waking(refs) }
func (d *Desktop) Targets() scuro.Targets    { return d.session.Targets() }

// SelectTarget chooses a host by its kind and its name in Targets.
func (d *Desktop) SelectTarget(kind, name string) scuro.Selection {
	return d.session.Select(kind, name)
}

// CheckHost reads the key of a new host. AddHost signs in and keeps the host, after
// the user compared the fingerprint. It returns a problem or "".
func (d *Desktop) CheckHost(q scuro.HostRequest) scuro.HostCheck { return d.session.CheckHost(q) }
func (d *Desktop) AddHost(token, fingerprint string) string {
	return d.session.AddHost(token, fingerprint)
}
func (d *Desktop) RemoveHost(name string) string { return d.session.RemoveHost(name) }

// PickKeyFile lets the user pick the private key for a host. Only ssh reads it.
func (d *Desktop) PickKeyFile() scuro.KeyFile {
	folder := ""
	if home, err := os.UserHomeDir(); err == nil {
		if at := filepath.Join(home, ".ssh"); isFolder(at) {
			folder = at
		}
	}
	path, err := dialog.OpenFileDialog(d.window, dialog.OpenDialogOptions{Title: "Select SSH Key", DefaultDirectory: folder, ShowHiddenFiles: true})
	if err != nil {
		return scuro.KeyFile{Error: "The file dialog did not open."}
	}
	return d.session.PickKeyFile(path)
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (d *Desktop) MachineDetails(ref string) scuro.Details { return d.session.Details(ref) }
func (d *Desktop) NetworkActivity(ref string) scuro.NetworkActivity {
	return d.session.NetworkActivity(ref)
}

// Live waits for news of Live View, so it can take as long as 20 seconds.
func (d *Desktop) Live(ref, cursor string) scuro.Live { return d.session.Live(ref, cursor) }
func (d *Desktop) EndLive(ref string)                 { d.session.EndLive(ref) }

// Terminal waits for news of the terminal in Live View, as Live does.
func (d *Desktop) Terminal(id, cursor string) scuro.TerminalView {
	return d.session.Terminal(id, cursor)
}
func (d *Desktop) StartTerminal(ref string, ssh bool, cols, rows int) scuro.TerminalStart {
	return d.session.StartTerminal(ref, ssh, cols, rows)
}
func (d *Desktop) TypeInTerminal(id string, input []scuro.TerminalInput) string {
	return d.session.TypeInTerminal(id, input)
}
func (d *Desktop) EndTerminal(id string) { d.session.EndTerminal(id) }

func (d *Desktop) BlockNetwork(ref string, block bool) scuro.Outcome {
	return d.session.BlockNetwork(ref, block)
}
func (d *Desktop) AllNetworkActivity() scuro.AllActivity { return d.session.AllNetworkActivity() }
func (d *Desktop) ReviewRule(site, action string) scuro.Comparison {
	return d.session.ReviewRule(site, action)
}
func (d *Desktop) ReadRecipe(ref string) scuro.Recipe { return d.session.ReadRecipe(ref) }
func (d *Desktop) PreviewMachine(n scuro.NewMachine) scuro.Plan {
	return d.session.PreviewNew(n)
}
func (d *Desktop) CheckSSH(ref string) scuro.SSH              { return d.session.CheckSSH(ref) }
func (d *Desktop) OpenTerminal(ref string) scuro.Launch       { return d.session.OpenTerminal(ref) }
func (d *Desktop) OpenShell(ref string) scuro.ShellLaunch     { return d.session.OpenShell(ref) }
func (d *Desktop) OpenDashboard() scuro.Launch                { return d.session.OpenDashboard() }
func (d *Desktop) OpenUpgrade() scuro.Launch                  { return d.session.OpenUpgrade() }
func (d *Desktop) CheckPeer(ref string) scuro.Check           { return d.session.CheckPeer(ref) }
func (d *Desktop) CreateMachine(token string) scuro.Outcome   { return d.session.Create(token, true) }
func (d *Desktop) SaveMachine(token string) scuro.Outcome     { return d.session.Create(token, false) }
func (d *Desktop) OpenLogs(ref string) scuro.Launch           { return d.session.OpenLogs(ref) }
func (d *Desktop) OpenConsole(ref string) scuro.Launch        { return d.session.OpenConsole(ref) }
func (d *Desktop) CheckPort(ref string, port int) scuro.Check { return d.session.CheckPort(ref, port) }
func (d *Desktop) CheckBoot(ref string) scuro.Check           { return d.session.CheckBoot(ref) }
func (d *Desktop) StopForward(ref string) scuro.Outcome       { return d.session.StopForward(ref) }
func (d *Desktop) AddForward(ref string, port, local int) scuro.Outcome {
	return d.session.AddForward(ref, port, local)
}

func (d *Desktop) StartMachine(ref string) scuro.Outcome       { return d.session.Change(ref, scuro.Start) }
func (d *Desktop) StopMachine(ref string) scuro.Outcome        { return d.session.Change(ref, scuro.Stop) }
func (d *Desktop) ControlMachines(action string) scuro.Outcome { return d.session.Control(action) }
func (d *Desktop) RestartMachine(ref string) scuro.Outcome {
	return d.session.Change(ref, scuro.Restart)
}
func (d *Desktop) PauseMachine(ref string) scuro.Outcome  { return d.session.Change(ref, scuro.Pause) }
func (d *Desktop) ResumeMachine(ref string) scuro.Outcome { return d.session.Change(ref, scuro.Resume) }

func (d *Desktop) ReviewPolicy(ref string) scuro.Document { return d.session.ReviewPolicy(ref) }
func (d *Desktop) ComparePolicy(file, ref string) scuro.Comparison {
	return d.session.ComparePolicy(file, ref)
}
func (d *Desktop) OpenApply(file, ref string) scuro.Launch { return d.session.OpenApply(file, ref) }
func (d *Desktop) ApplyPolicy(token string) scuro.Outcome  { return d.session.ApplyPolicy(token) }
func (d *Desktop) EditPolicy(ref string) scuro.Draft       { return d.session.EditPolicy(ref) }
func (d *Desktop) ReviewEdit(token string, e scuro.PolicyEdits) scuro.Comparison {
	return d.session.ReviewEdit(token, e)
}
func (d *Desktop) PreviewRemove(ref string) scuro.Removal   { return d.session.PreviewRemove(ref) }
func (d *Desktop) RemoveMachine(token string) scuro.Outcome { return d.session.Remove(token) }
func (d *Desktop) SetLabel(ref, label string) scuro.Outcome { return d.session.SetLabel(ref, label) }

func (d *Desktop) PreviewClone(ref, label string) scuro.Clone {
	return d.session.PreviewClone(ref, label)
}
func (d *Desktop) CloneMachine(token string) scuro.Outcome { return d.session.Clone(token) }

func (d *Desktop) PreviewDelete(ref string) scuro.Deletion  { return d.session.PreviewDelete(ref) }
func (d *Desktop) DeleteStorage(token string) scuro.Outcome { return d.session.Delete(token) }

func (d *Desktop) PrepareVaultJob(ref string) scuro.VaultJob { return d.session.PrepareVaultJob(ref) }
func (d *Desktop) RunVaultJob(token string, withImage bool) scuro.VaultJobResult {
	return d.session.RunVaultJob(token, withImage)
}
func (d *Desktop) CancelVaultJob(token string) { d.session.CancelVaultJob(token) }

// PickVaultFile supplies only a native selection to the session. The page
// cannot provide a filename, and Desktop never reads either key.
func (d *Desktop) PickVaultFile(token string, key bool) scuro.VaultFile {
	name, backup, ok := d.session.VaultFileDialog(token)
	if !ok {
		return scuro.VaultFile{Error: "The vault operation has expired. Close it and try again."}
	}
	var path string
	var err error
	if backup && !key {
		path, err = dialog.SaveFileDialog(d.window, dialog.SaveDialogOptions{
			Title: "Save Vault Backup", DefaultFilename: name, CanCreateDirectories: true,
		})
	} else {
		title := "Select Vault Backup"
		if key && backup {
			title = "Select Public Recovery Key"
		} else if key {
			title = "Select Private Recovery Key"
		}
		path, err = dialog.OpenFileDialog(d.window, dialog.OpenDialogOptions{Title: title})
	}
	if err != nil {
		return scuro.VaultFile{Error: "The file dialog did not open."}
	}
	return d.session.SetVaultFile(token, key, path)
}

func (d *Desktop) BuildRecipes() scuro.BuildRecipes { return d.session.BuildRecipes() }
func (d *Desktop) PreviewBuild(q scuro.BuildRequest) scuro.BuildPreview {
	return d.session.PreviewBuild(q)
}
func (d *Desktop) OpenKeySetup(token string) scuro.Launch { return d.session.OpenKeySetup(token) }
func (d *Desktop) OpenBuild(token string) scuro.Launch    { return d.session.OpenBuild(token) }
func (d *Desktop) PreviewRebuild(image string, newer bool) scuro.RebuildReview {
	return d.session.PreviewRebuild(image, newer)
}
func (d *Desktop) OpenRebuild(token string) scuro.Launch { return d.session.OpenRebuild(token) }

func (d *Desktop) CreateProject(name string) scuro.Outcome { return d.session.CreateProject(name) }
func (d *Desktop) RenameProject(ref, name string) scuro.Outcome {
	return d.session.RenameProject(ref, name)
}
func (d *Desktop) PreviewProject(q scuro.ProjectRequest) scuro.ProjectReview {
	return d.session.PreviewProject(q)
}
func (d *Desktop) ApplyProject(token string) scuro.Outcome { return d.session.ApplyProject(token) }

// SavePolicy lets the user choose a new file for the policy of a machine.
func (d *Desktop) SavePolicy(ref string) scuro.Saved {
	name, problem := d.session.PolicyFileName(ref)
	if problem != "" {
		return scuro.Saved{Error: problem}
	}
	path, err := dialog.SaveFileDialog(d.window, dialog.SaveDialogOptions{
		Title: "Save Policy", DefaultFilename: name, CanCreateDirectories: true, Filters: policyFiles,
	})
	if err != nil {
		return scuro.Saved{Error: "The file dialog did not open."}
	}
	return d.session.SavePolicy(ref, path)
}

var policyFiles = []dialog.FileFilter{{DisplayName: "Policy Files (*.json)", Pattern: "*.json"}}
var specFiles = []dialog.FileFilter{{DisplayName: "Image Spec Files (*.json)", Pattern: "*.json"}}

// OpenSpecFile lets the user pick a spec.json file for an image build.
// The page never supplies a host file path.
func (d *Desktop) OpenSpecFile() scuro.SpecFile {
	path, err := dialog.OpenFileDialog(d.window, dialog.OpenDialogOptions{
		Title: "Select Image Spec File", Filters: specFiles,
	})
	if err != nil {
		return scuro.SpecFile{Error: "The file dialog did not open."}
	}
	if path == "" {
		return scuro.SpecFile{Cancelled: true}
	}
	return d.session.OpenSpecFile(path)
}

// CheckPolicyFile lets the user pick the file. The page never supplies a path.
func (d *Desktop) CheckPolicyFile() scuro.Document {
	path, none := d.pickPolicy("Check Policy File")
	if path == "" {
		return none
	}
	return d.session.CheckFile(path)
}

// OpenRecipe lets the user pick the policy file for a new machine.
func (d *Desktop) OpenRecipe() scuro.Recipe {
	path, none := d.pickPolicy("Select Policy File")
	if path == "" {
		return scuro.Recipe{Document: none}
	}
	return d.session.OpenRecipe(path)
}

// PickCopyFiles lets the user pick files to copy to a machine.
func (d *Desktop) PickCopyFiles() scuro.Pick {
	paths, err := dialog.OpenMultipleFilesDialog(d.window, dialog.OpenDialogOptions{Title: "Choose Files to Copy"})
	if err != nil {
		return scuro.Pick{Error: "The file dialog did not open."}
	}
	return d.session.PickSources(paths)
}

// PickCopyFolder lets the user pick one folder to copy to a machine.
func (d *Desktop) PickCopyFolder() scuro.Pick {
	path, err := dialog.OpenDirectoryDialog(d.window, dialog.OpenDialogOptions{Title: "Choose a Folder to Copy"})
	switch {
	case err != nil:
		return scuro.Pick{Error: "The folder dialog did not open."}
	case path == "":
		return scuro.Pick{Cancelled: true}
	}
	return d.session.PickSources([]string{path})
}

// PickCopyPlace lets the user pick the folder for copies from a machine.
func (d *Desktop) PickCopyPlace() scuro.Pick {
	path, err := dialog.OpenDirectoryDialog(d.window, dialog.OpenDialogOptions{Title: "Choose Where to Save", CanCreateDirectories: true})
	if err != nil {
		return scuro.Pick{Error: "The folder dialog did not open."}
	}
	return d.session.PickPlace(path)
}

func (d *Desktop) CopyFiles(q scuro.CopyRequest) scuro.Outcome { return d.session.Copy(q) }
func (d *Desktop) CancelCopy()                                 { d.session.CancelCopy() }
func (d *Desktop) OpenReceived() string                        { return d.session.OpenReceived() }

func (d *Desktop) pickPolicy(title string) (path string, none scuro.Document) {
	path, err := dialog.OpenFileDialog(d.window, dialog.OpenDialogOptions{
		Title: title, Filters: policyFiles,
	})
	if err != nil {
		return "", scuro.Document{Error: "The file dialog did not open."}
	}
	return path, scuro.Document{Cancelled: path == ""}
}

func (d *Desktop) start(ctx context.Context) {
	d.window = ctx
	if d.place != nil {
		window.Restore(*d.place)
	}
}

// close is the answer to every request to close the window. The page asks the
// user, so the window stays until the page calls Leave.
func (d *Desktop) close(ctx context.Context) (prevent bool) {
	if !d.leaving.Load() && d.session.CanEnd() {
		if since := d.asked.Load(); since == 0 || time.Since(time.Unix(0, since)) < pageLimit {
			d.asked.CompareAndSwap(0, time.Now().UnixNano())
			dialog.EventsEmit(ctx, "closing")
			return true
		}
		// The page does not answer. The window must close, and nothing is lost
		// if the machines keep running.
		_ = d.session.KeepMachines()
	}
	// Without its place, the next window has the default one, so an error here
	// is not worth a message.
	if now, ok := window.Current(ctx, d.place); ok {
		_ = d.file.Save(now)
	}
	return false
}

// pageLimit is how long the page has to react to a request to close.
const pageLimit = 5 * time.Second

// Closing tells the page what ends with the window. If nothing does, the window
// closes.
func (d *Desktop) Closing() scuro.Closing {
	d.asked.Store(0)
	c := d.session.Closing()
	if c.Empty() {
		d.Leave()
	}
	return c
}

// KeepMachines keeps the machines running without Desktop. It returns a problem
// or "".
func (d *Desktop) KeepMachines() string {
	if d.session.KeepMachines() != nil {
		return "Desktop could not keep the machines running."
	}
	return ""
}

// Leave closes the window without a question.
func (d *Desktop) Leave() {
	d.leaving.Store(true)
	dialog.Quit(d.window)
}

func main() {
	if len(os.Args) == 2 && strings.TrimLeft(os.Args[1], "-") == "version" {
		a := (&Desktop{}).About()
		fmt.Printf("Scuro Desktop %s (%s)\n", a.Version, a.Revision)
		return
	}
	ui, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := &Desktop{session: scuro.NewSession(ctx)}
	app.session.Prefetch()
	app.file, _ = preferences.DefaultWindow() // an empty path keeps nothing
	app.place, _ = app.file.Load()
	settings := &options.App{
		Title:     "Scuro Desktop",
		Frameless: runtime.GOOS == "windows",
		Windows:   &windows.Options{DisableFramelessWindowDecorations: true, WebviewUserDataPath: preferences.PageFolder()},
		Linux:     &linux.Options{Icon: icon, ProgramName: "scuro-desktop"},
		Mac: &mac.Options{
			About: &mac.AboutInfo{Title: "Scuro Desktop", Message: app.About().Version, Icon: icon},
			// Escape closes a dialog. It must not change the window too.
			DisableEscapeExitsFullscreen: true,
			// Without this, Tab goes only to text fields.
			Preferences: &mac.Preferences{TabFocusesLinks: mac.Enabled},
		},
		Width: window.Width, Height: window.Height, MinWidth: window.MinWidth, MinHeight: window.MinHeight,
		AssetServer:      &assetserver.Options{Assets: ui},
		BackgroundColour: options.NewRGB(15, 15, 18),
		// A file that is dropped on the window must not replace the page.
		DragAndDrop:   &options.DragAndDrop{DisableWebViewDrop: true},
		Bind:          []interface{}{app},
		OnStartup:     app.start,
		OnBeforeClose: app.close,
		OnShutdown:    func(context.Context) { cancel() },
	}
	window.Prepare(settings, app.place)
	if err := wails.Run(settings); err != nil {
		log.Fatal(err)
	}
}
