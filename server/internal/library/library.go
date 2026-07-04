package library

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Node represents one entry in the shared folder tree.
type Node struct {
	Name     string  `json:"name"`
	Path     string  `json:"path"` // path relative to the shared root
	IsDir    bool    `json:"isDir"`
	Children []*Node `json:"children,omitempty"`
	// Only populated for video files
	Subtitles []string `json:"subtitles,omitempty"`
}

var videoExts = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".mov": true, ".webm": true,
}

var subtitleExts = map[string]bool{
	".srt": true, ".vtt": true, ".ass": true, ".sub": true,
}

// BuildTree walks root and returns a Node tree. Subtitle files are attached
// to sibling video files with the same base name, not listed separately.
func BuildTree(root string) (*Node, error) {
	return walk(root, "")
}

func walk(absPath, relPath string) (*Node, error) {
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, err
	}

	name := filepath.Base(absPath)
	node := &Node{Name: name, Path: relPath, IsDir: info.IsDir()}

	if !info.IsDir() {
		return node, nil
	}

	entries, err := os.ReadDir(absPath)
	if err != nil {
		return nil, err
	}

	// Index subtitle files by their base name (without extension) so we can
	// attach them to the matching video file.
	subsByBase := map[string][]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if subtitleExts[ext] {
			base := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			subsByBase[base] = append(subsByBase[base], e.Name())
		}
	}

	var children []*Node
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !e.IsDir() && subtitleExts[ext] {
			continue // handled as an attachment, not a standalone node
		}

		childAbs := filepath.Join(absPath, e.Name())
		childRel := filepath.ToSlash(filepath.Join(relPath, e.Name()))

		child, err := walk(childAbs, childRel)
		if err != nil {
			continue // skip unreadable entries rather than failing the whole tree
		}

		if !e.IsDir() && videoExts[ext] {
			base := strings.TrimSuffix(e.Name(), ext)
			child.Subtitles = subsByBase[base]
		}

		children = append(children, child)
	}

	sort.Slice(children, func(i, j int) bool {
		if children[i].IsDir != children[j].IsDir {
			return children[i].IsDir // directories first
		}
		return children[i].Name < children[j].Name
	})

	node.Children = children
	return node, nil
}

// FilterTree returns a copy of root containing only paths that are either
// exactly an allowed path, a descendant of one, or an ancestor directory
// needed to reach one (so the tree stays navigable).
func FilterTree(root *Node, allowedPaths []string) *Node {
	if isAllowed(root.Path, allowedPaths) {
		return root // whole subtree allowed, keep as-is
	}

	if !root.IsDir {
		return nil // a file that isn't itself allowed and isn't under an allowed dir
	}

	var kept []*Node
	for _, child := range root.Children {
		if filtered := FilterTree(child, allowedPaths); filtered != nil {
			kept = append(kept, filtered)
		}
	}

	if len(kept) == 0 {
		return nil
	}

	copy := *root
	copy.Children = kept
	return &copy
}

func isAllowed(path string, allowedPaths []string) bool {
	path = filepath.ToSlash(path)
	for _, allowed := range allowedPaths {
		allowedNorm := filepath.ToSlash(allowed)
		if path == allowedNorm || strings.HasPrefix(path, allowedNorm+"/") {
			return true
		}
	}
	return false
}
