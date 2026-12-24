// Package rbf reads Quartus raw binary files, the configuration bitstreams of
// Intel/Altera FPGAs. It supports the Cyclone IV E EP4CE6, the FPGA in the
// EverDrive-N8 PRO, and the Cyclone II EP2C5, the FPGA in the original
// EverDrive-N8.
//
// ParseCyclone4 validates an EP4CE6 file and restores the uncompressed bitstream, in
// which configuration bits sit at fixed positions. Each fabric frame carries a
// CRC-16, so a parsed bitstream has been checked against the integrity data in
// the file itself. ParseCyclone2 does the same for an EP2C5 file.
//
// DetectFamily tells which of the two functions to use. It reads the offset of
// the sync byte, which is different for the two supported parts. Other parts can
// use the same offsets, so only the parser shows that a file is supported.
//
// The package only reads. It does not interpret configuration bits: it knows
// nothing about lookup tables or routing, and a valid file is not necessarily
// a safe design.
//
// # Sources
//
// Altera does not publish the format. The facts in this package come from other
// projects, from files that Quartus made and from released FPGA designs.
//
// Cyclone IV E EP4CE6:
//
//   - The [pluribus notes] describe the header lanes, the length field of an
//     uncompressed file, the CRCs, the postamble and the compression. The
//     project compared its decoder with Quartus on 70 file pairs.
//   - The [Cyclone CRAM Mapper] gives the EP4CE6 geometry: 1752 frames of 210
//     bytes, of which frames 25 to 1751 have a CRC. It also gives the CRC
//     polynomial and initial value.
//   - The part signature and the length gaps of 5 and 7 in compressed files are
//     our measurements. They come from the packs in [edn8-pro-pub], other
//     EverDrive-N8 PRO mapper files and the files of the Cyclone CRAM Mapper.
//
// Cyclone II EP2C5:
//
//   - The [cyclone2-re] notes describe the container of the larger EP2C35: the
//     option words, the header CRC, the frame CRC and the six frames that
//     contain each byte four times.
//   - The EP2C5 sizes, the compression and the length field are our
//     measurements. They come from Quartus II 13.0sp1 builds and the
//     [OpenFirmware releases] for the EverDrive-N8.
//
// These items are not known: the meaning of the design ID and of bit 9 of the
// part signature, the length rule and the header CRC rule of a compressed EP2C5
// file, and a signature that separates the EP4CE6 from the EP4CE10.
//
// [pluribus notes]: https://github.com/awtoau/pluribus/blob/1ceeb20c74a488006165758326a3c3f3f44f7259/docs/altera/cycloneIV/cycloneiv-bitstream.md
// [Cyclone CRAM Mapper]: https://github.com/14sea/Cyclone_CRAM_Mapper/tree/221f790286eda0bb47e03080c6f7ab0e72377bb6
// [edn8-pro-pub]: https://github.com/krikzz/edn8-pro-pub
// [cyclone2-re]: https://github.com/cramt/cyclone2-re/blob/a4ee9e1ff78de2461e9e3a24b0a793ee103c0be9/README.md#container-format-phase-1
// [OpenFirmware releases]: https://github.com/LuiskAycardi/OpenFirmware-EverDrive-N8-ChinaVersion/releases
package rbf
