package locale

var localeEL = &Locale{
	Locale:                  "el",
	DeprecatedMessage:       "Η χρήση του %s έχει καταργηθεί από το sing-box %s και θα αφαιρεθεί στο sing-box %s. Δείτε την τεκμηρίωση για οδηγίες μετεγκατάστασης.",
	DeprecatedMessageNoLink: "Η χρήση του %s έχει καταργηθεί από το sing-box %s και θα αφαιρεθεί στο sing-box %s.",
	InsecureFeatureMessage:  "Η χρήση του %s θεωρείται μη ασφαλής στο γραφικό πρόγραμμα-πελάτη του sing-box για %s. Για να χρησιμοποιήσετε αυτήν τη λειτουργία, ενεργοποιήστε τη μη ασφαλή λειτουργία στις `Ρυθμίσεις - Πυρήνας - Μη ασφαλής λειτουργία`.",
	ExternalPathFeature:     "Η πρόσβαση στο %s (εκτός του καταλόγου εργασίας) θεωρείται μη ασφαλής στο γραφικό πρόγραμμα-πελάτη του sing-box για %s. Για να την επιτρέψετε, ενεργοποιήστε τη μη ασφαλή λειτουργία στις `Ρυθμίσεις - Πυρήνας - Μη ασφαλής λειτουργία`.",
	TailscaleInitializing:   "Αρχικοποίηση",
	TailscaleInUse:          "Σε χρήση από άλλον χρήστη",
	TailscaleNeedsLogin:     "Απαιτείται σύνδεση",
	TailscaleNeedsApproval:  "Απαιτείται έγκριση",
	TailscaleStopped:        "Διακόπηκε",
	TailscaleStarting:       "Εκκίνηση",
	TailscaleRunning:        "Σε λειτουργία",
	TaildropReceiving:       "Λήψη %[1]s από %[2]s",
	TaildropReceived:        "Λήφθηκε %[1]s από %[2]s",
	TaildropSendCanceled:    "Η αποστολή του %s ακυρώθηκε από τον παραλήπτη",
	VPNConnecting:           "Σύνδεση",
	VPNAuthentication:       "Απαιτείται έλεγχος ταυτότητας",
	VPNConnected:            "Συνδεδεμένο",
	VPNError:                "Σφάλμα",
	Unknown:                 "Άγνωστο",
}
