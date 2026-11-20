/** Popular Vietnamese NAPAS VietQR bank BINs for Host payout account selection. */
export interface NapasBank {
  bin: string;
  shortName: string;
}

export const NAPAS_BANKS: readonly NapasBank[] = [
  { bin: "970436", shortName: "Vietcombank" },
  { bin: "970407", shortName: "Techcombank" },
  { bin: "970422", shortName: "MB Bank" },
  { bin: "970416", shortName: "ACB" },
  { bin: "970418", shortName: "BIDV" },
  { bin: "970415", shortName: "VietinBank" },
  { bin: "970432", shortName: "VPBank" },
  { bin: "970423", shortName: "TPBank" },
  { bin: "970403", shortName: "Sacombank" },
  { bin: "970405", shortName: "Agribank" },
  { bin: "970441", shortName: "VIB" },
  { bin: "970437", shortName: "HDBank" },
  { bin: "970426", shortName: "MSB" },
  { bin: "970448", shortName: "OCB Bank" },
  { bin: "970440", shortName: "SeABank" },
  { bin: "970443", shortName: "SHB" },
  { bin: "970431", shortName: "Eximbank" },
  { bin: "970449", shortName: "LPBank" },
  { bin: "970428", shortName: "Nam A Bank" },
  { bin: "970412", shortName: "PVcomBank" },
  { bin: "546034", shortName: "CAKE by VPBank" },
  { bin: "963388", shortName: "Timo" },
];
