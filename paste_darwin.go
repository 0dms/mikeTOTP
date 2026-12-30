package main

/*
int pasteAllowed(void);
int pasteKeysHeld(void);
int sendPaste(void);
*/
import "C"
import "errors"

func pasteSupported() bool { return true }

type macPaster struct{}

func openPaster() (paster, error) {
	if C.pasteAllowed() == 0 {
		return nil, errors.New("allow mikeTOTP in Accessibility settings")
	}
	return macPaster{}, nil
}
func (macPaster) keysHeld() (bool, error) { return C.pasteKeysHeld() != 0, nil }
func (macPaster) paste() error {
	if C.sendPaste() == 0 {
		return errors.New("macOS refused the paste keys")
	}
	return nil
}
func (macPaster) close() {}
