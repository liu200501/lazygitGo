package app

import (
	"net/mail"
	"strings"
)

// coAuthor is one person named by a Co-authored-by line of a commit message.
type coAuthor struct {
	Name  string
	Email string
}

// commitCoAuthors returns the people the Co-authored-by trailers of a commit
// message name, in the order they are written and each once. Git reads
// trailers from the last paragraph of the message, as the Add co-author action
// writes them, so a line of the same shape higher up is only text.
func commitCoAuthors(message string) []coAuthor {
	message = strings.TrimRight(strings.ReplaceAll(message, "\r\n", "\n"), "\n ")
	paragraph := message
	if i := strings.LastIndex(message, "\n\n"); i >= 0 {
		paragraph = message[i+2:]
	}
	var people []coAuthor
	seen := map[string]bool{}
	for _, line := range strings.Split(paragraph, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "co-authored-by") {
			continue
		}
		address, err := mail.ParseAddress(strings.TrimSpace(value))
		if err != nil {
			continue
		}
		person := coAuthor{Name: address.Name, Email: address.Address}
		id := strings.ToLower(person.Email) + "\x00" + strings.ToLower(person.Name)
		if seen[id] {
			continue
		}
		seen[id] = true
		people = append(people, person)
	}
	return people
}

// label is the person as Git writes an identity: "Name <email>".
func (p coAuthor) label() string {
	switch {
	case p.Name == "":
		return p.Email
	case p.Email == "":
		return p.Name
	}
	return p.Name + " <" + p.Email + ">"
}
