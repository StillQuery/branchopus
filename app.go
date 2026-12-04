package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed wails.json
var wailsConfigData []byte

var pngMagicHeader = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// App owns the native window and the in-memory directory index.
type App struct {
	ctx   context.Context
	mu    sync.RWMutex
	index *TreeIndex
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// ChooseAndScan opens a native folder picker and builds an index in the
// background Wails call. The UI remains responsive while this method runs.
func (a *App) ChooseAndScan() (ScanSummary, error) {
	root, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择要查看的文件夹",
	})
	if err != nil {
		return ScanSummary{}, err
	}
	if root == "" {
		return ScanSummary{Cancelled: true}, nil
	}
	return a.Scan(root)
}

// Scan builds a fresh immutable index, then swaps it in atomically.
func (a *App) Scan(root string) (ScanSummary, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return ScanSummary{}, err
	}
	idx, summary, err := BuildIndex(abs)
	if err != nil {
		return ScanSummary{}, err
	}
	a.mu.Lock()
	a.index = idx
	a.mu.Unlock()
	return summary, nil
}

func (a *App) Query(req QueryRequest) (QueryResult, error) {
	a.mu.RLock()
	idx := a.index
	a.mu.RUnlock()
	if idx == nil {
		return QueryResult{}, errors.New("请先选择文件夹")
	}
	return idx.Query(req), nil
}

func (a *App) RootNode() (RenderNode, error) {
	a.mu.RLock()
	idx := a.index
	a.mu.RUnlock()
	if idx == nil {
		return RenderNode{}, errors.New("请先选择文件夹")
	}
	return idx.RootNode(), nil
}

func (a *App) LoadChildren(req ChildrenRequest) (ChildrenResult, error) {
	a.mu.RLock()
	idx := a.index
	a.mu.RUnlock()
	if idx == nil {
		return ChildrenResult{}, errors.New("请先选择文件夹")
	}
	return idx.ChildrenOf(req), nil
}

func (a *App) NodePath(id int, rootID int) ([]RenderNode, error) {
	a.mu.RLock()
	idx := a.index
	a.mu.RUnlock()
	if idx == nil {
		return nil, errors.New("请先选择文件夹")
	}
	return idx.PathTo(id, rootID), nil
}

// OpenInExplorer opens a directory in Windows Explorer. For files, Explorer
// opens the containing directory and selects the requested file.
func (a *App) OpenInExplorer(path string) error {
	args, err := explorerArgs(path)
	if err != nil {
		return err
	}
	cmd := exec.Command("explorer.exe", args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open in File Explorer: %w", err)
	}
	return cmd.Process.Release()
}

// CopyPath copies a normalised absolute path to the system clipboard and
// returns the exact text that was copied.
func (a *App) CopyPath(path string) (string, error) {
	abs, err := absolutePath(path)
	if err != nil {
		return "", err
	}
	if err := runtime.ClipboardSetText(a.ctx, abs); err != nil {
		return "", fmt.Errorf("copy path: %w", err)
	}
	return abs, nil
}

// AppVersion returns the product version declared in wails.json.
func (a *App) AppVersion() string {
	return parseWailsVersion(wailsConfigData)
}

// CopyText copies plain text (such as the rendered text directory tree) to the
// system clipboard.
func (a *App) CopyText(text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("没有可复制的内容")
	}
	if err := runtime.ClipboardSetText(a.ctx, text); err != nil {
		return fmt.Errorf("copy text: %w", err)
	}
	return nil
}

// ExportTreePNG opens a native save dialog and writes the rendered PNG data URL
// to disk. Returns an empty path without error if the user cancels the dialog.
func (a *App) ExportTreePNG(suggestedName string, dataURL string) (string, error) {
	pngBytes, err := decodePNGDataURL(dataURL)
	if err != nil {
		return "", err
	}
	target, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出当前分叉树图片",
		DefaultFilename: sanitizeExportFilename(suggestedName),
		Filters: []runtime.FileFilter{
			{DisplayName: "PNG 图片 (*.png)", Pattern: "*.png"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("open save dialog: %w", err)
	}
	if strings.TrimSpace(target) == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(target), ".png") {
		target += ".png"
	}
	if err := os.WriteFile(target, pngBytes, 0o644); err != nil {
		return "", fmt.Errorf("write png: %w", err)
	}
	return target, nil
}

func parseWailsVersion(data []byte) string {
	var cfg struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(cfg.Info.ProductVersion), "v")
}

func decodePNGDataURL(dataURL string) ([]byte, error) {
	const prefix = "data:image/png;base64,"
	raw := strings.TrimSpace(dataURL)
	if !strings.HasPrefix(raw, prefix) {
		return nil, errors.New("导出的图片数据格式无效")
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(raw, prefix))
	if err != nil {
		return nil, fmt.Errorf("解码图片数据失败: %w", err)
	}
	if len(decoded) < len(pngMagicHeader) || string(decoded[:len(pngMagicHeader)]) != string(pngMagicHeader) {
		return nil, errors.New("导出的内容不是有效的 PNG 图片")
	}
	return decoded, nil
}

func sanitizeExportFilename(name string) string {
	trimmed := strings.TrimSpace(name)
	trimmed = strings.TrimSuffix(trimmed, ".png")
	trimmed = strings.TrimSuffix(trimmed, ".PNG")
	var b strings.Builder
	for _, r := range trimmed {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('-')
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.Trim(b.String(), " .-")
	if cleaned == "" {
		cleaned = "branchopus-tree"
	}
	return cleaned + ".png"
}

func explorerArgs(path string) ([]string, error) {
	abs, err := absolutePath(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("inspect path: %w", err)
	}
	if info.IsDir() {
		return []string{abs}, nil
	}
	return []string{"/select," + abs}, nil
}

func absolutePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("path is empty")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve absolute path: %w", err)
	}
	return filepath.Clean(abs), nil
}
