package usb

import "encoding/binary"

const (
	descriptorsMagic   = 1
	stringsMagic       = 2
	descriptorsMagicV2 = 3

	hasFSDesc = 1
	hasHSDesc = 2
	hasSSDesc = 4
	hasOSDesc = 8

	dtInterface    = 0x04
	dtEndpoint     = 0x05
	dtSSEndpointCp = 0x30

	adbClass    = 0xff
	adbSubclass = 0x42
	adbProtocol = 1

	epOut       = 0x01
	epIn        = 0x82
	xferBulk    = 0x02
	ssMaxBurst  = 4
	maxPacketFS = 64
	maxPacketHS = 512
	maxPacketSS = 1024

	langEnUS       = 0x0409
	interfaceLabel = "ADB Interface"

	osDescVersion    = 1
	osDescCompatID   = 4
	osDescProperties = 5
	osPropString     = 1

	// Windows loads WinUSB for this compatible ID, and adb.exe finds devices
	// by this interface GUID. Both as in AOSP's adbd.
	winUSB       = "WINUSB"
	guidProperty = "DeviceInterfaceGUID"
	adbGUID      = "{F72FE0D4-CBCB-407D-8814-9ED673D0DD6B}"
)

func interfaceDescriptor() []byte {
	return []byte{9, dtInterface, 0, 0, 2, adbClass, adbSubclass, adbProtocol, 1}
}

func endpointDescriptor(addr byte, maxPacket uint16) []byte {
	b := []byte{7, dtEndpoint, addr, xferBulk}
	b = binary.LittleEndian.AppendUint16(b, maxPacket)
	return append(b, 0)
}

func ssCompanionDescriptor() []byte {
	return []byte{6, dtSSEndpointCp, ssMaxBurst, 0, 0, 0}
}

func functionDescriptors(maxPacket uint16) []byte {
	b := interfaceDescriptor()
	b = append(b, endpointDescriptor(epOut, maxPacket)...)
	return append(b, endpointDescriptor(epIn, maxPacket)...)
}

func superSpeedDescriptors() []byte {
	b := interfaceDescriptor()
	b = append(b, endpointDescriptor(epOut, maxPacketSS)...)
	b = append(b, ssCompanionDescriptor()...)
	b = append(b, endpointDescriptor(epIn, maxPacketSS)...)
	return append(b, ssCompanionDescriptor()...)
}

func osDescHeader(index uint16, body []byte) []byte {
	b := []byte{0}
	b = binary.LittleEndian.AppendUint32(b, uint32(11+len(body)))
	b = binary.LittleEndian.AppendUint16(b, osDescVersion)
	b = binary.LittleEndian.AppendUint16(b, index)
	b = binary.LittleEndian.AppendUint16(b, 1)
	return append(b, body...)
}

// The kernel takes the property as NUL-terminated ASCII and sends UTF-16.
func osDescriptors() []byte {
	compat := make([]byte, 24)
	compat[1] = 1
	copy(compat[2:10], winUSB)

	name, value := guidProperty+"\x00", adbGUID+"\x00"
	prop := binary.LittleEndian.AppendUint32(nil, uint32(14+len(name)+len(value)))
	prop = binary.LittleEndian.AppendUint32(prop, osPropString)
	prop = binary.LittleEndian.AppendUint16(prop, uint16(len(name)))
	prop = append(prop, name...)
	prop = binary.LittleEndian.AppendUint32(prop, uint32(len(value)))
	prop = append(prop, value...)

	return append(osDescHeader(osDescCompatID, compat), osDescHeader(osDescProperties, prop)...)
}

func withHeader(magic uint32, body []byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, magic)
	b = binary.LittleEndian.AppendUint32(b, uint32(8+len(body)))
	return append(b, body...)
}

func DescriptorsV2() []byte {
	return descriptorsV2(hasFSDesc | hasHSDesc | hasSSDesc)
}

// DescriptorsV2Windows is DescriptorsV2 with Microsoft OS descriptors.
func DescriptorsV2Windows() []byte {
	return descriptorsV2(hasFSDesc | hasHSDesc | hasSSDesc | hasOSDesc)
}

func descriptorsV2(flags uint32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, flags)
	b = binary.LittleEndian.AppendUint32(b, 3)
	b = binary.LittleEndian.AppendUint32(b, 3)
	b = binary.LittleEndian.AppendUint32(b, 5)
	if flags&hasOSDesc != 0 {
		b = binary.LittleEndian.AppendUint32(b, 2)
	}
	b = append(b, functionDescriptors(maxPacketFS)...)
	b = append(b, functionDescriptors(maxPacketHS)...)
	b = append(b, superSpeedDescriptors()...)
	if flags&hasOSDesc != 0 {
		b = append(b, osDescriptors()...)
	}
	return withHeader(descriptorsMagicV2, b)
}

func DescriptorsV1() []byte {
	b := binary.LittleEndian.AppendUint32(nil, 3)
	b = binary.LittleEndian.AppendUint32(b, 3)
	b = append(b, functionDescriptors(maxPacketFS)...)
	b = append(b, functionDescriptors(maxPacketHS)...)
	return withHeader(descriptorsMagic, b)
}

func Strings() []byte {
	b := binary.LittleEndian.AppendUint32(nil, 1)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = binary.LittleEndian.AppendUint16(b, langEnUS)
	b = append(b, interfaceLabel...)
	b = append(b, 0)
	return withHeader(stringsMagic, b)
}
