package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

var rootDir string

func safePath(userPath string) (string, error) {
	resolved := filepath.Join(rootDir, userPath)
	resolved, err := filepath.Abs(resolved)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(resolved, rootDir) {
		return "", fmt.Errorf("access denied: path is outside root directory")
	}
	return resolved, nil
}

var readOnly = true
var destructive = false
var idempotent = false
var openWorld = true

func listFilesTool() (mcp.Tool, server.ToolHandlerFunc) {

	tool := mcp.NewTool("list_files",
		mcp.WithDescription("..."),
		mcp.WithToolAnnotation(mcp.ToolAnnotation{
			ReadOnlyHint:    &readOnly,
			DestructiveHint: &destructive,
			IdempotentHint:  &idempotent,
			OpenWorldHint:   &openWorld,
		}),
		mcp.WithString("directory",
			mcp.Description("Subdirectory to search within. Defaults to root if not provided."),
		),
	)
	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		dir := req.GetString("directory", "")
		targetPath, err := safePath(dir)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		entries, err := os.ReadDir(targetPath)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		type Entry struct {
			Name string `json:"name"`
			Type string `json:"type"`
			Size *int64 `json:"size,omitempty"`
		}

		var result []Entry
		for _, e := range entries {
			entry := Entry{Name: e.Name()}
			if e.IsDir() {
				entry.Type = "directory"
			} else {
				entry.Type = "file"
				info, _ := e.Info()
				size := info.Size()
				entry.Size = &size
			}
			result = append(result, entry)
		}

		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
	return tool, handler
}

func searchFilesTool() (mcp.Tool, server.ToolHandlerFunc) {
	tool := mcp.NewTool("search_files",
		mcp.WithDescription(
			"Search for files by name pattern within the allowed root directory. "+
				"Use this when you know what kind of file you're looking for but not exactly where it is. "+
				"Searches recursively through all subdirectories.",
		),
		mcp.WithToolAnnotation(mcp.ToolAnnotation{
			ReadOnlyHint:    &readOnly,
			DestructiveHint: &destructive,
			IdempotentHint:  &idempotent,
			OpenWorldHint:   &openWorld,
		}),
		mcp.WithString("pattern",
			mcp.Required(),
			mcp.Description("Search pattern to match against file names. Example: '.ts', 'README', 'package.json'"),
		),
		mcp.WithString("directory",
			mcp.Description("Subdirectory to search within. Defaults to root if not provided."),
		),
	)
	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		pattern, err := req.RequireString("pattern")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		dir := req.GetString("directory", "")

		targetPath, err := safePath(dir)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		var matches []string
		filepath.Walk(targetPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if !info.IsDir() && strings.Contains(info.Name(), pattern) {
				rel, _ := filepath.Rel(rootDir, path)
				matches = append(matches, rel)
			}
			return nil
		})

		data, _ := json.MarshalIndent(matches, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
	return tool, handler
}

func readFileTool() (mcp.Tool, server.ToolHandlerFunc) {
	tool := mcp.NewTool("read_file",
		mcp.WithDescription(
			"Read the contents of a specific file. "+
				"Use this after list_files or search_files to read a file you've located. "+
				"Only works for text files.",
		),
		mcp.WithToolAnnotation(mcp.ToolAnnotation{
			ReadOnlyHint:    &readOnly,
			DestructiveHint: &destructive,
			IdempotentHint:  &idempotent,
			OpenWorldHint:   &openWorld,
		}),
		mcp.WithString("filepath",
			mcp.Required(),
			mcp.Description("Relative path to the file from the root directory. Example: 'projects/myapp/README.md'"),
		),
	)
	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		fp, err := req.RequireString("filepath")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		targetPath, err := safePath(fp)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		data, err := os.ReadFile(targetPath)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("file not found: %s", fp)), nil
		}

		return mcp.NewToolResultText(string(data)), nil
	}
	return tool, handler
}

func main() {
	rootDir = os.Getenv("MCP_ROOT_DIR")
	if rootDir == "" {
		home, _ := os.UserHomeDir()
		rootDir = filepath.Join(home, "repositories")
	}
	rootDir, _ = filepath.Abs(rootDir)

	log.Printf("Filesystem MCP server running, root: %s", rootDir)

	s := server.NewMCPServer(
		"filesystem",
		"1.0.0",
		server.WithToolCapabilities(true),
	)

	s.AddTool(listFilesTool())
	s.AddTool(searchFilesTool())
	s.AddTool(readFileTool())

	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("Server error: %v", err)
	}

}
