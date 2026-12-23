package main

import (
	"context"
	"flag"
	"fmt"
	"net/netip"
	"os"

	"github.com/skip2/go-qrcode"
	"syncvoice/internal/phonemic"
)

func main() {
	addr := flag.String("ip", "", "Private IPv4 of this PC (example: 192.168.1.20)")
	flag.Parse()
	if err := run(*addr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(value string) error {
	ip, err := netip.ParseAddr(value)
	if err != nil || !ip.Is4() || !ip.IsPrivate() {
		return fmt.Errorf("specify this PC's private IPv4 with -ip, as shown in StatHop")
	}
	output, err := phonemic.OpenCable()
	if err != nil {
		return err
	}
	defer output.Close()
	listener, err := phonemic.Listen(ip)
	if err != nil {
		return err
	}
	defer listener.Close()
	link := listener.Link()
	fmt.Println("Scan or copy this microphone link to your phone (expires in 5 minutes):")
	if qr, err := qrcode.New(link, qrcode.Medium); err == nil {
		fmt.Print(qr.ToSmallString(false))
	}
	fmt.Println(link)
	fmt.Println("In Windows apps select CABLE Output as the microphone. Ctrl+C stops the receiver.")
	err = listener.Serve(context.Background(), output.WriteFrame, func(state phonemic.State) {
		if state == phonemic.Reconnecting {
			fmt.Println("Connection lost. Waiting up to 2 minutes for the phone.")
		} else {
			fmt.Println("Microphone connected.")
		}
	})
	if err == nil {
		fmt.Println("Microphone disconnected. Run again to pair another session.")
	}
	return err
}
