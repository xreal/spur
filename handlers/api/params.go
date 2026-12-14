package api

import "app/analytics"

// The inputs several reports share.
var (
	limitParam = Param{Name: "limit", Type: "integer", Description: "How many rows to list, 1 to 100; 50 when left out."}

	devices     = []string{"", string(analytics.Desktop), string(analytics.Mobile), string(analytics.Tablet)}
	deviceParam = Param{Name: "device", Type: "string", Enum: nonEmpty(devices),
		Description: "Count only visits on this kind of device; every device when left out."}
)

func device(in Input) (analytics.Device, error) {
	device, err := in.Choice("device", devices...)

	return analytics.Device(device), err
}
