package identity

import (
	"strings"

	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

const maxDeviceLength = 100

// Device is the place of a sign-in.
type Device struct {
	// Key tells the devices of a user apart. The database keeps only its hash.
	Key string
	// Name is what the user sees in the list of sessions. It may be empty.
	Name string
}

// Browser describes a browser by its long-lived key and the User-Agent header.
func Browser(key, userAgent string) Device {
	return Device{Key: "browser " + key, Name: browserName(userAgent)}
}

// Application describes a device by the name that the application gives. It has no
// better key, so two devices with one name look the same.
func Application(name string) (Device, error) {
	name = strings.TrimSpace(name)
	var check validation.Checker
	check.Line("deviceName", name, 1, maxDeviceLength)
	if err := check.Err(); err != nil {
		return Device{}, err
	}
	return Device{Key: "application " + name, Name: name}, nil
}

func (d Device) name() *string {
	if d.Name == "" {
		return nil
	}
	return &d.Name
}

// The first match wins: most browsers also name the ones they want to look like, and
// Android names Linux.
var (
	browsers = [][2]string{
		{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"},
		{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"},
		{"Safari/", "Safari"},
	}
	systems = [][2]string{
		{"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Windows", "Windows"},
		{"CrOS", "ChromeOS"}, {"Mac OS X", "macOS"}, {"Linux", "Linux"},
	}
)

// browserName keeps two words of User-Agent. The rest would only help to recognize
// the person.
func browserName(userAgent string) string {
	var words []string
	for _, known := range [][][2]string{browsers, systems} {
		for _, name := range known {
			if strings.Contains(userAgent, name[0]) {
				words = append(words, name[1])
				break
			}
		}
	}
	return strings.Join(words, ", ")
}
