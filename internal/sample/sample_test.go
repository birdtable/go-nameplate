package sample

import (
	"bytes"
	"debug/macho"
	"testing"
)

// What it costs when this fails: the other tests hold a program that is none, and prove nothing of a real
// one. Go's own reader, which shares no code with this package, takes each form.
func TestWhatItMakesIsReadAsAProgram(t *testing.T) {
	t.Parallel()
	plain := Program(macho.CpuArm64, "hello")
	signed := Sign(plain, Signature{Identifier: "example.demo"})
	for name, program := range map[string][]byte{"plain": plain, "signed": signed} {
		file, err := macho.NewFile(bytes.NewReader(program))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if file.Type != macho.TypeExec || file.Cpu != macho.CpuArm64 {
			t.Errorf("%s: a %s for %s", name, file.Type, file.Cpu)
		}
	}
	fat, err := macho.NewFatFile(bytes.NewReader(Universal(signed, Program(macho.CpuAmd64, "hello"))))
	if err != nil {
		t.Fatal(err)
	}
	if len(fat.Arches) != 2 || fat.Arches[0].Cpu != macho.CpuArm64 || fat.Arches[1].Cpu != macho.CpuAmd64 {
		t.Errorf("the processors are %+v", fat.Arches)
	}
}
