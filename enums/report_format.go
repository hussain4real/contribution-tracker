package enums

type ReportFormat string

const (
	ReportFormatPdf ReportFormat = "pdf"
	ReportFormatCsv ReportFormat = "csv"
)

func AllReportFormats() []ReportFormat {
	return []ReportFormat{
		ReportFormatPdf,
		ReportFormatCsv,
	}
}

func (f ReportFormat) Valid() bool {
	switch f {
	case ReportFormatPdf, ReportFormatCsv:
		return true
	default:
		return false
	}
}

func (f ReportFormat) String() string {
	return string(f)
}

func (f ReportFormat) Label() string {
	switch f {
	case ReportFormatPdf:
		return "PDF"
	case ReportFormatCsv:
		return "CSV"
	default:
		return string(f)
	}
}

func (f ReportFormat) MimeType() string {
	switch f {
	case ReportFormatPdf:
		return "application/pdf"
	case ReportFormatCsv:
		return "text/csv"
	default:
		return ""
	}
}
