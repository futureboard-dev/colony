package spec

import (
	"strings"
	"testing"
)

func TestSplitSectionsRoundTrip(t *testing.T) {
	cases := map[string]string{
		"code block":  "# A\ntext\n```sh\n# not a heading\n```\n## B\nmore\n",
		"tilde fence": "# A\n~~~\n# x\n~~~\n# B\n",
		"crlf":        "# A\r\ntext\r\n## B\r\nmore\r\n",
		"no headings": "just\ntext\n",
		"no final nl": "# A\ntext\n## B\nlast",
		"preamble":    "intro\n# A\nx\n",
		"empty":       "",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if got := JoinSections(SplitSections(in)); got != in {
				t.Errorf("round trip changed bytes: %q != %q", got, in)
			}
		})
	}
}

func TestSplitSectionsBoundaries(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"code block hashes stay", "# A\n```\n# x\n```\n# B\n", []string{"# A\n```\n# x\n```\n", "# B\n"}},
		{"longer fence needs longer close", "# A\n````\n```\n# x\n````\n# B\n", []string{"# A\n````\n```\n# x\n````\n", "# B\n"}},
		{"parent excludes subsections", "# A\n## B\n### C\n", []string{"# A\n", "## B\n", "### C\n"}},
		{"preamble own section", "intro\n# A\n", []string{"intro\n", "# A\n"}},
		{"no headings one section", "a\nb\n", []string{"a\nb\n"}},
		{"hash without space is text", "#tag\n# A\n", []string{"#tag\n", "# A\n"}},
		{"seven hashes is text", "# A\n####### x\n", []string{"# A\n####### x\n"}},
		{"crlf heading", "# A\r\nx\r\n# B\r\n", []string{"# A\r\nx\r\n", "# B\r\n"}},
		{"unclosed fence runs to end", "# A\n```\n# B\n", []string{"# A\n```\n# B\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SplitSections(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("section %d: got %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestMarkSections(t *testing.T) {
	got, err := MarkSections("intro\n# A\nx\n## B\ny")
	if err != nil {
		t.Fatal(err)
	}
	want := "<<<SECTION S01>>>\nintro\n<<<SECTION S02>>>\n# A\nx\n<<<SECTION S03>>>\n## B\ny"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarkSectionsRejectsMarkerLines(t *testing.T) {
	for _, line := range []string{"<<<END>>>", "<<<DONE>>>", "<<<REPLACE S03>>>", "<<<INSERT AFTER S05>>>", "<<<DELETE S07>>>", "<<<SECTION S01>>>", "<<<END>>>\r", "    <<<END>>>", "<<<END>>> ", "\t<<<DONE>>>  "} {
		in := "# A\ntext\n" + line + "\n"
		_, err := MarkSections(in)
		if err == nil || !strings.Contains(err.Error(), "line 3") {
			t.Errorf("%q: want error naming line 3, got %v", line, err)
		}
		if _, err := ApplySectionOps(in, []SectionOp{{Kind: SectionDelete, ID: "S01"}}); err == nil {
			t.Errorf("%q: apply should reject", line)
		}
	}
	if _, err := MarkSections("# A\nuse <<<END>>> inline\n"); err != nil {
		t.Errorf("inline marker text should be allowed: %v", err)
	}
}

const mergeSrc = "intro\n# A\na\n## B\nb\n## C\nc"

func TestMergeUntouchedSectionsByteIdentical(t *testing.T) {
	reply := "chatter\n<<<REPLACE S03>>>\n## B\nnew b\n<<<END>>>\n<<<DONE>>>\ntrailing"
	got, err := MergeSectionReply(mergeSrc, reply)
	if err != nil {
		t.Fatal(err)
	}
	want := "intro\n# A\na\n## B\nnew b\n## C\nc"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMergeDeleteAndReplace(t *testing.T) {
	reply := "<<<DELETE S02>>>\n<<<REPLACE S04>>>\n## C\nz\n<<<END>>>\n<<<DONE>>>\n"
	got, err := MergeSectionReply(mergeSrc, reply)
	if err != nil {
		t.Fatal(err)
	}
	if want := "intro\n## B\nb\n## C\nz\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMergeInsertsInReplyOrder(t *testing.T) {
	reply := "<<<INSERT AFTER S02>>>\n### one\n<<<END>>>\n<<<INSERT AFTER S02>>>\n### two\n<<<END>>>\n<<<DONE>>>\n"
	got, err := MergeSectionReply(mergeSrc, reply)
	if err != nil {
		t.Fatal(err)
	}
	if want := "intro\n# A\na\n### one\n### two\n## B\nb\n## C\nc"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMergeInsertAfterLastSectionWithoutNewline(t *testing.T) {
	reply := "<<<INSERT AFTER S04>>>\n## D\n<<<END>>>\n<<<DONE>>>\n"
	got, err := MergeSectionReply(mergeSrc, reply)
	if err != nil {
		t.Fatal(err)
	}
	if want := mergeSrc + "\n## D\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMergeInsertAfterDeletedSection(t *testing.T) {
	reply := "<<<DELETE S03>>>\n<<<INSERT AFTER S03>>>\n## X\n<<<END>>>\n<<<DONE>>>\n"
	got, err := MergeSectionReply(mergeSrc, reply)
	if err != nil {
		t.Fatal(err)
	}
	if want := "intro\n# A\na\n## X\n## C\nc"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMergeBodyKeepsCRLF(t *testing.T) {
	reply := "<<<REPLACE S01>>>\r\n# A\r\nnew\r\n<<<END>>>\r\n<<<DONE>>>\r\n"
	got, err := MergeSectionReply("# A\r\nold\r\n## B\r\nb\r\n", reply)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# A\r\nnew\r\n## B\r\nb\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMergeFailures(t *testing.T) {
	tests := []struct {
		name, reply, wantErr string
	}{
		{"missing DONE", "<<<REPLACE S02>>>\nx\n<<<END>>>\n", "<<<DONE>>>"},
		{"unknown ID", "<<<DELETE S09>>>\n<<<DONE>>>\n", "unknown section S09"},
		{"invalid ID", "<<<DELETE>>>\n<<<DONE>>>\n", "unexpected marker"},
		{"stray END", "<<<END>>>\n<<<DONE>>>\n", "unexpected marker"},
		{"replace twice", "<<<REPLACE S02>>>\nx\n<<<END>>>\n<<<REPLACE S02>>>\ny\n<<<END>>>\n<<<DONE>>>\n", "more than once"},
		{"replace and delete", "<<<REPLACE S02>>>\nx\n<<<END>>>\n<<<DELETE S02>>>\n<<<DONE>>>\n", "more than once"},
		{"delete twice", "<<<DELETE S02>>>\n<<<DELETE S02>>>\n<<<DONE>>>\n", "more than once"},
		{"unclosed at DONE", "<<<REPLACE S02>>>\nx\n<<<DONE>>>\n", "not closed"},
		{"unclosed at next op", "<<<REPLACE S02>>>\nx\n<<<DELETE S03>>>\n<<<DONE>>>\n", "not closed"},
		{"unclosed at EOF", "<<<REPLACE S02>>>\nx\n", "not closed"},
		{"no operations", "nothing to change\n<<<DONE>>>\n", "no operations"},
		{"empty reply", "", "<<<DONE>>>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MergeSectionReply(mergeSrc, tt.reply)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("want error containing %q, got %v", tt.wantErr, err)
			}
			if got != "" {
				t.Errorf("want empty result on failure, got %q", got)
			}
		})
	}
}

func TestParseSectionReplyIgnoresAfterDone(t *testing.T) {
	ops, err := ParseSectionReply("<<<DELETE S02>>>\n<<<DONE>>>\n<<<DELETE S03>>>\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0] != (SectionOp{Kind: SectionDelete, ID: "S02"}) {
		t.Errorf("got %+v", ops)
	}
}

func TestParseSectionReplyDropsEchoedSectionMarkers(t *testing.T) {
	for _, reply := range []string{
		"<<<REPLACE S01>>>\n<<<SECTION S01>>>\n# B\nnew\n<<<END>>>\n<<<DONE>>>",
		"<<<INSERT AFTER S01>>>\n<<<SECTION S02>>>\n# B\nnew\n<<<END>>>\n<<<DONE>>>",
	} {
		ops, err := ParseSectionReply(reply)
		if err != nil {
			t.Fatal(err)
		}
		if len(ops) != 1 || ops[0].Body != "# B\nnew\n" {
			t.Errorf("got %+v", ops)
		}
		out, err := MergeSectionReply("# A\nold\n", reply)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "<<<") {
			t.Errorf("marker leaked into merged spec: %q", out)
		}
		if _, err := MarkSections(out); err != nil {
			t.Errorf("merged spec must be revisable: %v", err)
		}
	}
}
