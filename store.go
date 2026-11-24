package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/one-entry-export-document-set/internal/exportdocs"
)

// fileFormatVersion is written into the data file so a later version of the
// tool can tell what it is reading.
const fileFormatVersion = 1

// maxArchive is how many past shipments are kept. A small exporter sends a few
// a week; a hundred is a couple of years of them, and the file stays a file a
// person can read.
const maxArchive = 100

// archived is a shipment kept to start the next one from. An exporter ships the
// same goods to the same buyer over and over, and the quickest safe way to
// raise the next set is to copy the last one and change what changed — which is
// only safe because the copy goes through the same checks.
type archived struct {
	SavedOn   exportdocs.Date     `json:"savedOn"`
	Reference string              `json:"reference"`
	Consignee string              `json:"consignee"`
	Shipment  exportdocs.Shipment `json:"shipment"`
}

// fileData is the whole contents of the data file.
type fileData struct {
	Version  int                 `json:"version"`
	Shipment exportdocs.Shipment `json:"shipment"`
	Archive  []archived          `json:"archive"`
}

// normalise puts the file's contents in standard form.
func (d fileData) normalise() fileData {
	d.Version = fileFormatVersion
	d.Shipment = d.Shipment.Normalise()
	for i := range d.Archive {
		d.Archive[i].Shipment = d.Archive[i].Shipment.Normalise()
	}
	return d
}

// store keeps the shipment in memory and writes the whole file out after every
// change. One shipment and a hundred past ones come to a few hundred kilobytes
// at most, so rewriting the file is both simpler and safer than editing it in
// place.
type store struct {
	mu   sync.RWMutex
	path string
	data fileData
}

// openStore reads the data file, or starts an empty shipment if there is no
// file yet. It does not create the file until something is saved.
func openStore(path string) (*store, error) {
	s := &store{path: path, data: fileData{}.normalise()}

	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return s, nil
	}

	var loaded fileData
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return nil, fmt.Errorf("reading %s: %w (move the file aside to start again)", path, err)
	}
	if loaded.Version > fileFormatVersion {
		return nil, fmt.Errorf("%s was written by a newer version of this tool (format %d, this build reads %d)",
			path, loaded.Version, fileFormatVersion)
	}
	s.data = loaded.normalise()
	return s, nil
}

// snapshot is a copy of the file's contents that a reader can use without
// holding the lock.
func (s *store) snapshot() fileData {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := s.data
	out.Shipment = s.data.Shipment
	out.Shipment.Lines = copyOf(s.data.Shipment.Lines)
	out.Shipment.Packages = copyOf(s.data.Shipment.Packages)
	out.Shipment.Declarations = copyOf(s.data.Shipment.Declarations)
	out.Archive = copyOf(s.data.Archive)
	return out
}

// copyOf duplicates a slice, keeping an empty one empty rather than letting it
// come out as nothing at all. A shipment with no goods on it yet has to answer
// with an empty list of them, not with a null the interface has to guess about.
func copyOf[T any](in []T) []T {
	out := make([]T, len(in))
	copy(out, in)
	return out
}

// shipment is the shipment as it stands.
func (s *store) shipment() exportdocs.Shipment { return s.snapshot().Shipment }

// change applies a change and saves the file. If saving fails the change is
// rolled back, so what is in memory always matches what is on disk.
func (s *store) change(apply func(d *fileData) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	before := s.data
	before.Shipment.Lines = copyOf(s.data.Shipment.Lines)
	before.Shipment.Packages = copyOf(s.data.Shipment.Packages)
	before.Shipment.Declarations = copyOf(s.data.Shipment.Declarations)
	before.Archive = copyOf(s.data.Archive)

	if err := apply(&s.data); err != nil {
		s.data = before
		return err
	}
	s.data = s.data.normalise()
	if err := s.save(); err != nil {
		s.data = before
		return err
	}
	return nil
}

// save writes the whole file atomically: a temporary file in the same
// directory, flushed to disk, then renamed over the old one. A crash therefore
// leaves either the old file or the new one, never half of either.
func (s *store) save() error {
	s.data.Version = fileFormatVersion

	body, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("preparing the shipment: %w", err)
	}
	body = append(body, '\n')

	dir := filepath.Dir(s.path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp*")
	if err != nil {
		return fmt.Errorf("writing %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // a no-op once the rename has succeeded

	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return fmt.Errorf("writing %s: %w", s.path, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("writing %s: %w", s.path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", s.path, err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", s.path, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replacing %s: %w", s.path, err)
	}
	return nil
}

// putShipment replaces the shipment. It is normalised on the way in and saved
// whatever state it is in: an exporter fills a shipment in over a morning, and
// a tool that refused to save an incomplete one would be useless. What is
// refused is the document set, not the record.
func (s *store) putShipment(next exportdocs.Shipment) (exportdocs.Shipment, error) {
	next = next.Normalise()
	err := s.change(func(d *fileData) error {
		d.Shipment = next
		return nil
	})
	return next, err
}

// archive keeps a copy of the shipment as it stands, to start a later one from.
func (s *store) archive() (archived, error) {
	var saved archived

	err := s.change(func(d *fileData) error {
		if len(d.Shipment.Lines) == 0 {
			return errors.New("there is nothing to keep: the shipment has no goods on it")
		}

		saved = archived{
			SavedOn:   exportdocs.Today(),
			Reference: shipmentReference(d.Shipment),
			Consignee: d.Shipment.Parties.Consignee.Name,
			Shipment:  d.Shipment,
		}

		// A reference saved twice replaces the earlier copy rather than piling
		// up beside it.
		for i, existing := range d.Archive {
			if existing.Reference == saved.Reference {
				d.Archive = append(d.Archive[:i], d.Archive[i+1:]...)
				break
			}
		}

		d.Archive = append([]archived{saved}, d.Archive...)
		if len(d.Archive) > maxArchive {
			d.Archive = d.Archive[:maxArchive]
		}
		return nil
	})
	return saved, err
}

// restore brings a kept shipment back as the one being worked on. The
// references and the dates come back with it: an exporter copying last month's
// shipment has to change them, and a blanked field is easier to miss than a
// wrong one.
func (s *store) restore(reference string) (exportdocs.Shipment, error) {
	var out exportdocs.Shipment

	err := s.change(func(d *fileData) error {
		for _, saved := range d.Archive {
			if saved.Reference == reference {
				d.Shipment = saved.Shipment
				out = saved.Shipment
				return nil
			}
		}
		return fmt.Errorf("there is no kept shipment called %q", reference)
	})
	return out, err
}

// forget removes a kept shipment.
func (s *store) forget(reference string) error {
	return s.change(func(d *fileData) error {
		for i, saved := range d.Archive {
			if saved.Reference == reference {
				d.Archive = append(d.Archive[:i], d.Archive[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("there is no kept shipment called %q", reference)
	})
}

// clear starts a new shipment, keeping the exporter's own details, the bank and
// the forwarder — which are the same on every shipment and the longest part to
// type.
func (s *store) clear() (exportdocs.Shipment, error) {
	var out exportdocs.Shipment

	err := s.change(func(d *fileData) error {
		next := exportdocs.Shipment{}
		next.Parties.Exporter = d.Shipment.Parties.Exporter
		next.Parties.Forwarder = d.Shipment.Parties.Forwarder
		next.Tax = d.Shipment.Tax
		next.Terms.Currency = d.Shipment.Terms.Currency
		next.Terms.CountryOfOrigin = d.Shipment.Terms.CountryOfOrigin
		next.Terms.PortOfLoading = d.Shipment.Terms.PortOfLoading
		next.Marks.OriginMark = d.Shipment.Marks.OriginMark
		next.Declarations = d.Shipment.Declarations
		next.References.InvoiceDate = exportdocs.Today()

		d.Shipment = next
		out = next
		return nil
	})
	return out, err
}

// loadSample replaces the shipment with a worked example.
func (s *store) loadSample(market exportdocs.Market) (exportdocs.Shipment, error) {
	sample := exportdocs.Sample(market)
	return s.putShipment(sample)
}

// shipmentReference is what a kept shipment is listed under: the invoice
// number, or the exporter's own reference, or the date.
func shipmentReference(s exportdocs.Shipment) string {
	for _, candidate := range []string{s.References.InvoiceNo, s.References.ExportRef, s.References.ProformaNo} {
		if strings.TrimSpace(candidate) != "" {
			return strings.TrimSpace(candidate)
		}
	}
	if !s.References.InvoiceDate.IsZero() {
		return s.References.InvoiceDate.String()
	}
	return exportdocs.Today().String()
}
