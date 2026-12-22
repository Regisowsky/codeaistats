package words

import "strings"

// Common Polish and English words of four letters or more, which say nothing about the person. Polish ones also without
// diacritics, as they are often typed.
var stopWords = set(`
about above after again against also always among another anything around away back because been before being below between
both came cannot come could does doing done down during each either else enough even ever every everything from further gets
getting give goes going gone good have having here hers herself himself into itself just keep know last least less like little
look made make makes many maybe mean might more most much must myself need needs never next none nothing only other others
ought ours ourselves over own please quite rather really right same shall should show since some something still such sure
take than thank thanks that their theirs them themselves then there these they thing things think this those though through
thus together under until upon used uses using very want wants well went were what whatever when where whether which while
whom whose will with within without would your yours yourself yourselves

albo aby bardzo bede będę bedzie będzie beda będą bedziesz będziesz bowiem byla była byli bylo było byly były bym byś
chce chcę chcesz choc choć chociaz chociaż ciebie cię czego czemu czy czyli często czesto dalej dla dlaczego dlatego dobra
dobrze dodatkowo dopiero gdy gdyby gdyz gdyż gdzie ich ile inne innego innej inny innych iz jaki jakie jakiej jakiś jakis
jakos jakoś jako jeden jedna jednak jednej jedno jego jemu jest jestem jesteś jestes jesteśmy jeszcze jeśli jesli jeżeli
jezeli juz już kazdy każdy kiedy ktora która ktore które ktorego którego ktorej której ktory który ktorych których ktos
ktoś lecz lub mają maja mamy masz mial miał miec mieć miedzy między mimo mnie moga mogą moge mogę mozemy możemy mozesz
możesz mozna można moze może mój moja moje musi musimy musisz musze muszę nadal nasz nasza nasze natomiast nawet niby nich
niego niej niemu nigdy nimi niz niż obok oraz około okolo owszem pana pani przed przede przez przy sama same samo siebie sobie
skoro stad stąd swoje swój swoj tak także takze taka takie takiego takiej taki takich tam tamten tamta tego tej temu ten
teraz tez też trochę troche trzeba twoja twoje twój twoj tych tylko tym tutaj wam wami was wasz wasza wasze wiec więc
według wedlug wiele wielu właśnie wlasnie wobec wszystko wszystkie wszystkich wtedy wy zaden żaden zadna żadna zawsze zeby
żeby żebym zebym żebyś zebys zostac zostać zostal został przecież przeciez ponieważ poniewaz naprawdę naprawde dzięki dzieki
proszę prosze
`)

func set(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}
