package modem

import "io"

// Port is a serial port to a modem.
type Port interface {
	io.ReadWriteCloser
}

// CarrierPort is a Port that can report the modem's DCD (carrier detect)
// line. Only ports opened with DCD checking turned on implement it: the USB
// serial chips on Heltec boards do not wire DCD, so it is off by default.
type CarrierPort interface {
	Port
	Carrier() (bool, error)
}

// Opener opens the modem's port. A Line calls it again after the port
// fails or vanishes (a USB modem unplugged).
type Opener func() (Port, error)
