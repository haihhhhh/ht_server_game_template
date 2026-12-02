package profile

import "errors"

const maxPreferencesBytes = 4096

var ErrPreferencesTooLong = errors.New("profile: preferences too large")

func (profileModule *Module) SetPreferences(value string) error {
	if len(value) > maxPreferencesBytes {
		return ErrPreferencesTooLong
	}
	profileModule.data.Preferences = value
	return nil
}
