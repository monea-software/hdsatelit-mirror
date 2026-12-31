# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""Writes languages.iss: the languages of the installer, the same as those of the program. Most of its words come with Inno Setup; here is
only the sentence about the licence. A language Inno Setup does not have gets the English words around it."""
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FILES = {"ar": "Arabic", "bg": "Bulgarian", "ca": "Catalan", "cs": "Czech", "da": "Danish", "de": "German", "el": "Greek", "es": "Spanish", "et": "Estonian", "fi": "Finnish", "fr": "French",
	"hr": "Croatian", "hu": "Hungarian", "is": "Icelandic", "it": "Italian", "ka": "Georgian", "lt": "Lithuanian", "lv": "Latvian", "nl": "Dutch", "no": "Norwegian", "pl": "Polish",
	"pt": "Portuguese", "ptbr": "BrazilianPortuguese", "ro": "Romanian", "ru": "Russian", "sk": "Slovak", "sl": "Slovenian", "sq": "Albanian", "sr": "SerbianLatin", "sv": "Swedish",
	"tr": "Turkish", "uk": "Ukrainian", "uz": "Uzbek", "zh": "ChineseSimplified"}
ACCEPT = {
	"en": "By clicking the install button you accept the licence (GNU GPL v2).",
	"ar": "بالنقر على زر التثبيت فإنك توافق على الترخيص (GNU GPL v2).",
	"bg": "Като щракнете върху бутона за инсталиране, приемате лиценза (GNU GPL v2).",
	"ca": "En fer clic al botó d'instal·lació accepteu la llicència (GNU GPL v2).",
	"cs": "Kliknutím na tlačítko instalace přijímáte licenci (GNU GPL v2).",
	"da": "Ved at klikke på installationsknappen accepterer du licensen (GNU GPL v2).",
	"de": "Mit einem Klick auf die Installationsschaltfläche akzeptierst du die Lizenz (GNU GPL v2).",
	"el": "Κάνοντας κλικ στο κουμπί εγκατάστασης αποδέχεστε την άδεια (GNU GPL v2).",
	"es": "Al hacer clic en el botón de instalación aceptas la licencia (GNU GPL v2).",
	"et": "Paigaldusnupule klõpsates nõustud litsentsiga (GNU GPL v2).",
	"fi": "Napsauttamalla asennuspainiketta hyväksyt lisenssin (GNU GPL v2).",
	"fr": "En cliquant sur le bouton d'installation, vous acceptez la licence (GNU GPL v2).",
	"hr": "Klikom na gumb za instalaciju prihvaćate licencu (GNU GPL v2).",
	"hu": "A telepítés gombra kattintva elfogadod a licencet (GNU GPL v2).",
	"is": "Með því að smella á uppsetningarhnappinn samþykkir þú leyfið (GNU GPL v2).",
	"it": "Facendo clic sul pulsante di installazione accetti la licenza (GNU GPL v2).",
	"ka": "ინსტალაციის ღილაკზე დაწკაპუნებით ეთანხმებით ლიცენზიას (GNU GPL v2).",
	"lt": "Spustelėdami diegimo mygtuką sutinkate su licencija (GNU GPL v2).",
	"lv": "Noklikšķinot uz instalēšanas pogas, jūs piekrītat licencei (GNU GPL v2).",
	"nl": "Door op de installatieknop te klikken accepteer je de licentie (GNU GPL v2).",
	"no": "Ved å klikke på installasjonsknappen godtar du lisensen (GNU GPL v2).",
	"pl": "Klikając przycisk instalacji, akceptujesz licencję (GNU GPL v2).",
	"pt": "Ao clicar no botão de instalação aceita a licença (GNU GPL v2).",
	"ptbr": "Ao clicar no botão de instalação você aceita a licença (GNU GPL v2).",
	"ro": "Dând clic pe butonul de instalare accepți licența (GNU GPL v2).",
	"ru": "Нажимая кнопку установки, вы принимаете лицензию (GNU GPL v2).",
	"sk": "Kliknutím na tlačidlo inštalácie prijímate licenciu (GNU GPL v2).",
	"sl": "S klikom na gumb za namestitev sprejmete licenco (GNU GPL v2).",
	"sq": "Duke klikuar butonin e instalimit pranoni licencën (GNU GPL v2).",
	"sr": "Klikom na dugme za instalaciju prihvatate licencu (GNU GPL v2).",
	"sv": "Genom att klicka på installationsknappen godkänner du licensen (GNU GPL v2).",
	"tr": "Kur düğmesine tıklayarak lisansı (GNU GPL v2) kabul etmiş olursunuz.",
	"uk": "Натискаючи кнопку встановлення, ви приймаєте ліцензію (GNU GPL v2).",
	"uz": "O'rnatish tugmasini bosish bilan siz litsenziyani (GNU GPL v2) qabul qilasiz.",
	"zh": "点击安装按钮即表示您接受许可证（GNU GPL v2）。",
}


def main():
	assert set(ACCEPT) == set(FILES) | {"en"}
	l = ["; made by texts.py", "[Languages]", 'Name: "en"; MessagesFile: "compiler:Default.isl"']
	l += ['Name: "%s"; MessagesFile: "compiler:Languages\\%s.isl"' % (n, FILES[n]) for n in sorted(FILES)]
	l += ["", "[CustomMessages]"] + ["%s.accept=%s" % (n, ACCEPT[n]) for n in sorted(ACCEPT)]
	with open(os.path.join(HERE, "languages.iss"), "w", encoding="utf-8-sig", newline="\r\n") as f:
		f.write("\n".join(l) + "\n")


if __name__ == "__main__":
	main()
