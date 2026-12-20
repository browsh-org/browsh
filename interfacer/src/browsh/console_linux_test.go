package browsh

import (
	"encoding/binary"
	"net"

	"github.com/gdamore/tcell"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPM mouse", func() {
	It("should turn GPM events into mouse events", func() {
		s, simulation := newTestBasicScreen(16)
		client, server := net.Pipe()
		go s.readGPM(client)
		defer client.Close()

		var request gpmConnect
		Expect(binary.Read(server, binary.NativeEndian, &request)).To(Succeed())
		Expect(binary.Size(request)).To(Equal(16))
		Expect(binary.Size(gpmEvent{})).To(Equal(28))
		Expect(request.Console).To(Equal(int32(1)))

		nextMouseEvent := func() *tcell.EventMouse {
			for {
				if event, ok := simulation.PollEvent().(*tcell.EventMouse); ok {
					return event
				}
			}
		}
		for _, example := range []struct {
			event  gpmEvent
			x, y   int
			button tcell.ButtonMask
		}{
			{gpmEvent{X: 3, Y: 2, Type: gpmMove}, 2, 1, tcell.ButtonNone},
			{gpmEvent{X: 3, Y: 2, Type: gpmDown | 16, Buttons: gpmButtonLeft}, 2, 1, tcell.Button1},
			{gpmEvent{X: 99, Y: 0, Type: gpmDrag, Buttons: gpmButtonLeft}, 9, 0, tcell.Button1},
			{gpmEvent{X: 3, Y: 2, Type: gpmUp | 16, Buttons: gpmButtonLeft}, 2, 1, tcell.ButtonNone},
			{gpmEvent{X: 3, Y: 2, Type: gpmMove, WheelDY: 1}, 2, 1, tcell.WheelUp},
			{gpmEvent{X: 3, Y: 2, Type: gpmMove, WheelDY: -1}, 2, 1, tcell.WheelDown},
		} {
			Expect(binary.Write(server, binary.NativeEndian, example.event)).To(Succeed())
			event := nextMouseEvent()
			x, y := event.Position()
			Expect([]int{x, y}).To(Equal([]int{example.x, example.y}))
			Expect(event.Buttons()).To(Equal(example.button))
		}
	})
})
