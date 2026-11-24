package exportdocs

// Two worked shipments, one from each market, for someone opening the tool for
// the first time and for the tests. Both are made up: the names, the addresses
// and the registration numbers are inventions, and the registration numbers
// are built to pass their own check digits so that the checks can be seen
// working rather than merely described.
//
// They are also deliberately ordinary. A hundred and sixty-eight cartons of
// knitwear on CIF terms and two hundred and thirty-five cartons of rattan
// furniture on FOB terms are the two shapes of shipment a small exporter in
// these two markets actually sends.

// DefaultDeclaration is the declaration an exporter commonly signs at the foot
// of a commercial invoice. It is a common form of words and not a prescribed
// one: a buyer, a bank or an importing customs authority may require something
// different, and some require nothing at all. Edit it to what yours asks for.
const DefaultDeclaration = "We declare that this invoice shows the actual price of the goods described, that no other invoice has been or will be issued for this shipment, and that the particulars stated are true and correct."

// Sample returns a worked shipment for a market.
func Sample(market Market) Shipment {
	if market == MarketPH {
		return samplePH()
	}
	return sampleIN()
}

// sampleIN is a knitwear shipment from Tiruppur to Hamburg on CIF terms,
// against a letter of credit, under a letter of undertaking.
func sampleIN() Shipment {
	return Shipment{
		Parties: Parties{
			Exporter: Exporter{
				Party: Party{
					Name:        "Vaagai Knitwear Exports LLP",
					Address:     "17 Kumaran Road\nMangalam Main Road\nTiruppur 641604\nTamil Nadu",
					Country:     "INDIA",
					CountryCode: "IN",
					Contact:     "Export documentation",
					Phone:       "+91 421 000 0000",
					Email:       "docs@example.in",
				},
				Market:    MarketIN,
				IEC:       "ABCDE1234F",
				GSTIN:     "29ABCDE1234F1ZW",
				LUTNumber: "AD290425000000X",
				ADCode:    "0510123",
				Bank: BankAccount{
					Name:    "Example Bank of India",
					Branch:  "Tiruppur Main Branch\nTiruppur 641601",
					Account: "000011112222",
					SWIFT:   "EXMPINBBTIR",
					IFSC:    "EXMP0000123",
					ADCode:  "0510123",
				},
			},
			Consignee: Party{
				Name:           "Nordwind Handel GmbH",
				Address:        "Speicherstrasse 44\n20457 Hamburg",
				Country:        "GERMANY",
				CountryCode:    "DE",
				ReferenceLabel: "EORI",
				Reference:      "DE000000000000000",
			},
			Notify: Party{
				Name:        "Elbe Customs Services GmbH",
				Address:     "Hafenstrasse 9\n20459 Hamburg",
				Country:     "GERMANY",
				CountryCode: "DE",
				Phone:       "+49 40 0000 000",
			},
			Forwarder: Party{
				Name:    "Seabridge Logistics Private Limited",
				Address: "2nd Floor, Harbour House\nRajaji Salai\nChennai 600001",
				Country: "INDIA",
				Contact: "Export desk",
				Phone:   "+91 44 0000 0000",
			},
		},
		Terms: Terms{
			Incoterm:                  "CIF",
			NamedPlace:                "Hamburg",
			Currency:                  "USD",
			Mode:                      ModeSea,
			PaymentTerms:              "Irrevocable letter of credit at sight, documents against payment",
			CountryOfOrigin:           "INDIA",
			CountryOfFinalDestination: "GERMANY",
			PortOfLoading:             "Chennai (INMAA)",
			PortOfDischarge:           "Hamburg (DEHAM)",
			PlaceOfDelivery:           "Hamburg",
			PlaceOfReceipt:            "Tiruppur",
			PreCarriageBy:             "Road",
			VesselFlight:              "MV Example Trader",
			VoyageNo:                  "024W",
			Containers:                "EXMU1234567 / 1 x 40' HC",
			PartialShipment:           "Not allowed",
			Transhipment:              "Allowed",
			ShipmentDate:              NewDate(2026, 11, 18),
		},
		References: References{
			InvoiceNo:          "VKE/EXP/2026-27/0184",
			InvoiceDate:        NewDate(2026, 11, 16),
			ProformaNo:         "VKE/PI/2026-27/0157",
			ProformaDate:       NewDate(2026, 9, 24),
			ProformaValidUntil: NewDate(2026, 10, 24),
			PurchaseOrderNo:    "NWH-2026-4471",
			PurchaseOrderDate:  NewDate(2026, 10, 2),
			ExportRef:          "JOB/2026/0411",
			BookingRef:         "SBL/CHN/884120",
		},
		Tax: Tax{Treatment: TreatmentINUnderLUT},
		Credit: Credit{
			Number:         "LC-DE-2026-558901",
			Date:           NewDate(2026, 10, 9),
			IssuingBank:    "Nordbank AG, Hamburg",
			AdvisingBank:   "Example Bank of India, Tiruppur",
			Currency:       "USD",
			Amount:         600000000, // USD 60,000.00
			TolerancePct:   500,       // 5%
			LatestShipment: NewDate(2026, 11, 30),
			Expiry:         NewDate(2026, 12, 15),
			PlaceOfExpiry:  "India",
		},
		Insurance: Insurance{
			Premium: 1550000,   // USD 155.00
			Value:   630000000, // USD 63,000.00
			Policy:  "MC/2026/00884",
			Insurer: "Example General Insurance Company Limited",
			Cover:   "Institute Cargo Clauses (A), warehouse to warehouse, including war and strikes",
		},
		Lines: []Line{
			{
				Ref:         "1",
				Description: "Men's T-shirts, knitted, 100% cotton single jersey, 180 GSM, round neck, short sleeve",
				HSCode:      "61091000",
				Unit:        "PCS",
				Qty:         12000000, // 12,000 PCS
				UnitPrice:   34500,    // USD 3.4500
				Note:        "Style VK-184, assorted sizes S-XXL, 4 colours",
			},
			{
				Ref:         "2",
				Description: "Men's polo shirts, knitted, 100% cotton pique, 220 GSM, ribbed collar",
				HSCode:      "61051000",
				Unit:        "PCS",
				Qty:         2400000, // 2,400 PCS
				UnitPrice:   57500,   // USD 5.7500
				Note:        "Style VK-212, assorted sizes M-XL, 3 colours",
			},
		},
		Packages: []PackageGroup{
			{
				Ref: "P1", LineRef: "1", Kind: "CARTON",
				Count: 120, QtyEach: 100000, // 100 PCS
				NetEach: 22500, GrossEach: 23800, // 22.500 / 23.800 kg
				Length: 600, Width: 400, Height: 350, // 60 x 40 x 35 cm
				Note: "5-ply corrugated, polybagged inner",
			},
			{
				Ref: "P2", LineRef: "2", Kind: "CARTON",
				Count: 48, QtyEach: 50000, // 50 PCS
				NetEach: 18000, GrossEach: 19200, // 18.000 / 19.200 kg
				Length: 600, Width: 400, Height: 300, // 60 x 40 x 30 cm
			},
		},
		Charges: Charges{
			Freight: 18500000, // USD 1,850.00
		},
		Marks: Marks{
			OriginMark:  "MADE IN INDIA",
			StartNumber: 1,
		},
		Declarations: []string{
			DefaultDeclaration,
			"The goods are wholly of Indian origin.",
		},
	}
}

// samplePH is a rattan furniture shipment from Cebu to Long Beach on FOB
// terms, on open account against a part advance, as a zero-rated export sale.
func samplePH() Shipment {
	return Shipment{
		Parties: Parties{
			Exporter: Exporter{
				Party: Party{
					Name:        "Mactan Rattan Works Inc.",
					Address:     "Lot 7, Mactan Economic Zone\nLapu-Lapu City 6015\nCebu",
					Country:     "PHILIPPINES",
					CountryCode: "PH",
					Contact:     "Export documentation",
					Phone:       "+63 32 000 0000",
					Email:       "docs@example.ph",
				},
				Market: MarketPH,
				TIN:    "123456789000",
				Bank: BankAccount{
					Name:    "Example Bank of the Philippines",
					Branch:  "Lapu-Lapu City Branch\nCebu",
					Account: "0000-1111-2222",
					SWIFT:   "EXMPPHMMCEB",
				},
			},
			Consignee: Party{
				Name:           "Harborline Home LLC",
				Address:        "2400 Dock Street\nLong Beach, California 90802",
				Country:        "UNITED STATES OF AMERICA",
				CountryCode:    "US",
				ReferenceLabel: "Importer no.",
				Reference:      "000000000",
			},
			Buyer: Party{
				Name:        "Harborline Trading Pte Ltd",
				Address:     "10 Keppel Road, #08-02\nSingapore 089058",
				Country:     "SINGAPORE",
				CountryCode: "SG",
			},
			Forwarder: Party{
				Name:    "Visayas Freight Services Inc.",
				Address: "Pier 4, North Reclamation Area\nCebu City 6000",
				Country: "PHILIPPINES",
				Contact: "Documentation",
				Phone:   "+63 32 000 0001",
			},
		},
		Terms: Terms{
			Incoterm:                  "FOB",
			NamedPlace:                "Cebu",
			Currency:                  "USD",
			Mode:                      ModeSea,
			PaymentTerms:              "30% advance on order, 70% at sight against scanned documents",
			TenorDays:                 0,
			CountryOfOrigin:           "PHILIPPINES",
			CountryOfFinalDestination: "UNITED STATES OF AMERICA",
			PortOfLoading:             "Cebu (PHCEB)",
			PortOfDischarge:           "Long Beach (USLGB)",
			PlaceOfDelivery:           "Long Beach",
			PlaceOfReceipt:            "Lapu-Lapu City",
			PreCarriageBy:             "Road",
			Containers:                "1 x 40' HC",
			PartialShipment:           "Not allowed",
			Transhipment:              "Allowed",
			ShipmentDate:              NewDate(2026, 11, 20),
		},
		References: References{
			InvoiceNo:          "MRW-2026-0338",
			InvoiceDate:        NewDate(2026, 11, 17),
			ProformaNo:         "MRW-PI-2026-0309",
			ProformaDate:       NewDate(2026, 9, 18),
			ProformaValidUntil: NewDate(2026, 10, 18),
			PurchaseOrderNo:    "HHL-PO-90412",
			PurchaseOrderDate:  NewDate(2026, 9, 30),
			ExportRef:          "MRW/SHIP/2026/112",
		},
		Tax: Tax{Treatment: TreatmentPHZeroRated},
		Lines: []Line{
			{
				Ref:         "1",
				Description: "Lounge chairs, frame of rattan, natural lacquer finish, with cushion",
				HSCode:      "94015300",
				Unit:        "PCS",
				Qty:         180000, // 180 PCS
				UnitPrice:   745000, // USD 74.50
				Note:        "Model MRW-LC-02",
			},
			{
				Ref:         "2",
				Description: "Side tables, rattan and solid wood, natural lacquer finish",
				HSCode:      "94038300",
				Unit:        "PCS",
				Qty:         220000, // 220 PCS
				UnitPrice:   387500, // USD 38.75
				Note:        "Model MRW-ST-04",
			},
		},
		Packages: []PackageGroup{
			{
				Ref: "P1", LineRef: "1", Kind: "CARTON",
				Count: 180, QtyEach: 1000, // 1 PCS
				NetEach: 6500, GrossEach: 7800,
				Length: 700, Width: 700, Height: 950,
				Note: "One chair per carton, knocked down",
			},
			{
				Ref: "P2", LineRef: "2", Kind: "CARTON",
				Count: 55, QtyEach: 4000, // 4 PCS
				NetEach: 11200, GrossEach: 12600,
				Length: 600, Width: 600, Height: 500,
			},
		},
		Charges: Charges{
			Packing: 4500000, // USD 450.00
			Inland:  2800000, // USD 280.00
		},
		Marks: Marks{
			OriginMark:  "MADE IN THE PHILIPPINES",
			StartNumber: 1,
		},
		Declarations: []string{
			DefaultDeclaration,
			"The goods are wholly of Philippine origin.",
		},
	}
}
