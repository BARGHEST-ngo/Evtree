package evtree

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"testing"
)

func testSHA(s string) Hash32 { return Hash32(sha256.Sum256([]byte(s))) }

func leafHash(name string, size int64, h Hash32) Hash32 {
	leafStr := fmt.Sprintf("evtree:v1:%s:%d:%s\n", name, size, hex.EncodeToString(h[:]))
	return Hash32(sha256.Sum256(append([]byte{0x00}, []byte(leafStr)...)))
}

type testChild struct {
	name string
	hash Hash32
}

func leafChild(name string, size int64, h Hash32) testChild {
	return testChild{name, leafHash(name, size, h)}
}

func dirHash(children ...testChild) Hash32 {
	buf := []byte{0x01}
	for _, c := range children {
		buf = binary.BigEndian.AppendUint64(buf, uint64(len(c.name)))
		buf = append(buf, c.name...)
		buf = append(buf, c.hash[:]...)
	}
	return Hash32(sha256.Sum256(buf))
}

func TestMerkleDeterminism(t *testing.T) {
	entries1 := []FileEntry{
		{Path: "a.txt", Size: 10, Sha256: testSHA("a")},
		{Path: "b.txt", Size: 20, Sha256: testSHA("b")},
		{Path: "c.txt", Size: 30, Sha256: testSHA("c")},
	}
	entries2 := []FileEntry{
		{Path: "c.txt", Size: 30, Sha256: testSHA("c")},
		{Path: "a.txt", Size: 10, Sha256: testSHA("a")},
		{Path: "b.txt", Size: 20, Sha256: testSHA("b")},
	}

	root1 := BuildMerkle(entries1).Hash
	root2 := BuildMerkle(entries2).Hash

	if root1 != root2 {
		t.Errorf("root must be identical regardless of input order:\n root1=%x\n root2=%x", root1, root2)
	}
}

func TestBuildMerkleEmpty(t *testing.T) {
	root := BuildMerkle(nil).Hash
	want := Hash32(sha256.Sum256([]byte{0x00}))
	if root != want {
		t.Errorf("empty tree: got %x, want %x", root, want)
	}
}

func TestBuildMerkleSingleEntry(t *testing.T) {
	sha := testSHA("hello-content")
	e := FileEntry{Path: "hello.txt", Size: 5, Sha256: sha}
	root := BuildMerkle([]FileEntry{e}).Hash

	want := dirHash(leafChild("hello.txt", 5, sha))
	if root != want {
		t.Errorf("single entry: got %x, want %x", root, want)
	}
}

func TestBuildMerkleTwoEntries(t *testing.T) {
	shaA := testSHA("content-a")
	shaB := testSHA("content-b")
	entries := []FileEntry{
		{Path: "a.txt", Size: 1, Sha256: shaA},
		{Path: "b.txt", Size: 2, Sha256: shaB},
	}
	root := BuildMerkle(entries).Hash

	want := dirHash(leafChild("a.txt", 1, shaA), leafChild("b.txt", 2, shaB))
	if root != want {
		t.Errorf("two entries: got %x, want %x", root, want)
	}
}

func TestBuildMerkleOddEntries(t *testing.T) {
	shaA := testSHA("a")
	shaB := testSHA("b")
	shaC := testSHA("c")
	entries := []FileEntry{
		{Path: "a.txt", Size: 1, Sha256: shaA},
		{Path: "b.txt", Size: 2, Sha256: shaB},
		{Path: "c.txt", Size: 3, Sha256: shaC},
	}
	root := BuildMerkle(entries).Hash

	if root == (Hash32{}) {
		t.Fatal("root must not be zero")
	}

	modified := []FileEntry{
		{Path: "a.txt", Size: 1, Sha256: shaA},
		{Path: "b.txt", Size: 2, Sha256: shaB},
		{Path: "c.txt", Size: 3, Sha256: testSHA("c-tampered")},
	}
	rootMod := BuildMerkle(modified).Hash

	if root == rootMod {
		t.Error("changing entry data must change the root")
	}
}

func TestBuildMerkleSubdirectories(t *testing.T) {
	shaMain := testSHA("main")
	shaRun := testSHA("run")
	shaHelp := testSHA("help")
	entries := []FileEntry{
		{Path: "main.go", Size: 100, Sha256: shaMain},
		{Path: "cmd/run.go", Size: 50, Sha256: shaRun},
		{Path: "cmd/help.go", Size: 30, Sha256: shaHelp},
	}
	tree := BuildMerkle(entries)

	hCmd := dirHash(leafChild("help.go", 30, shaHelp), leafChild("run.go", 50, shaRun))
	want := dirHash(testChild{"cmd", hCmd}, leafChild("main.go", 100, shaMain))

	if tree.Hash != want {
		t.Errorf("subdirectories: got %x, want %x", tree.Hash, want)
	}

	if tree.Children["cmd"].Hash != hCmd {
		t.Errorf("cmd dir hash: got %x, want %x", tree.Children["cmd"].Hash, hCmd)
	}
}

func TestBuildMerklePathNormalization(t *testing.T) {
	sha := testSHA("f")
	r1 := BuildMerkle([]FileEntry{{Path: "dir/file.txt", Size: 10, Sha256: sha}}).Hash
	r2 := BuildMerkle([]FileEntry{{Path: "dir//file.txt", Size: 10, Sha256: sha}}).Hash
	r3 := BuildMerkle([]FileEntry{{Path: "/dir/file.txt", Size: 10, Sha256: sha}}).Hash

	if r1 != r2 || r1 != r3 {
		t.Errorf("normalized paths should produce same root:\n r1=%x\n r2=%x\n r3=%x", r1, r2, r3)
	}
}

func TestBuildMerkleSizeMatters(t *testing.T) {
	sha := testSHA("same-content")
	r1 := BuildMerkle([]FileEntry{{Path: "f.txt", Size: 1, Sha256: sha}}).Hash
	r2 := BuildMerkle([]FileEntry{{Path: "f.txt", Size: 2, Sha256: sha}}).Hash

	if r1 == r2 {
		t.Error("different sizes must produce different roots")
	}
}

func TestBuildMerklePathMatters(t *testing.T) {
	sha := testSHA("same-content")
	r1 := BuildMerkle([]FileEntry{{Path: "a.txt", Size: 1, Sha256: sha}}).Hash
	r2 := BuildMerkle([]FileEntry{{Path: "b.txt", Size: 1, Sha256: sha}}).Hash

	if r1 == r2 {
		t.Error("different paths must produce different roots")
	}
}

func TestDirectoryRenameChangesRoot(t *testing.T) {
	h := Hash32{1}
	a := BuildMerkle([]FileEntry{
		{Path: "dcim/x.txt", Size: 3, Sha256: h},
		{Path: "zz.txt", Size: 1, Sha256: h},
	})
	b := BuildMerkle([]FileEntry{
		{Path: "downloads/x.txt", Size: 3, Sha256: h},
		{Path: "zz.txt", Size: 1, Sha256: h},
	})
	if a.Hash == b.Hash {
		t.Error("expected root hash to change when a directory is renamed")
	}
}
