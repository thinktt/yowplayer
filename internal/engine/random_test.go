package engine

import (
	"encoding/json"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestApplyRandomSetting(t *testing.T) {
	log = logrus.New().WithField("test", true)
	for _, test := range []struct{ request, want string }{
		{`{}`, "50"},
		{`{"randomIsOff":true}`, "0"},
		{`{"randomOverride":0}`, "0"},
		{`{"randomOverride":25}`, "25"},
		{`{"randomIsOff":true,"randomOverride":25}`, "0"},
	} {
		var settings Settings
		if err := json.Unmarshal([]byte(test.request), &settings); err != nil {
			t.Fatal(err)
		}
		settings.CmpVals.Rnd = "50"
		applyRandomSetting(&settings)
		if got := settings.CmpVals.Rnd; got != test.want {
			t.Errorf("request %s set rnd to %q, want %q", test.request, got, test.want)
		}
	}
}
