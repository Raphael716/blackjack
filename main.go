package main

import (
	"image/color"
	"io"
	"log"
	"math"
	"math/rand"
	"os"
	"strconv"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/text"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
)

const (
	stateBet     = "mise"
	stateDealing = "distribution"
	statePlayer  = "joueur"
	stateDealer  = "banque"
	stateEnd     = "fin"

	cardWidth   = 110
	cardHeight  = 160
	cardSpacing = 36

	tableCenterX = 340
	dealerRowY   = 150
	playerRowY   = 320

	windowWidth  = 920
	windowHeight = 540

	panelStartX = 660
	panelWidth  = 260

	deckOriginX   = panelStartX + panelWidth/2
	deckOriginY   = 90
	animationLerp = 0.12
	scaleLerp     = 0.16

	audioSampleRate = 44100
	flipSoundPath   = "sounds/flipcard-91468.mp3"
	winSoundPath    = "sounds/soft-treble-win-fade-out-ending-sound-effect-416829.mp3"
)

var (
	tableColor         = color.RGBA{10, 94, 70, 255}
	tableHighlight     = color.RGBA{16, 120, 90, 255}
	tableShadow        = color.RGBA{6, 72, 58, 255}
	tableGlow          = color.RGBA{0, 0, 0, 90}
	panelColor         = color.RGBA{18, 36, 40, 245}
	panelBorder        = color.RGBA{219, 178, 65, 255}
	panelAccent        = color.RGBA{40, 82, 76, 255}
	bannerColor        = color.RGBA{28, 46, 44, 230}
	bannerBorder       = color.RGBA{70, 110, 102, 180}
	buttonPrimary      = color.RGBA{213, 162, 46, 255}
	buttonPrimaryHover = color.RGBA{236, 190, 78, 255}
	buttonSurface      = color.RGBA{46, 86, 74, 255}
	buttonSurfaceHover = color.RGBA{72, 118, 103, 255}
	scoreBoxColor      = color.RGBA{32, 72, 62, 220}
	messageBoxColor    = color.RGBA{20, 40, 38, 220}
	textMain           = color.RGBA{242, 245, 243, 255}
	textMuted          = color.RGBA{206, 214, 212, 255}
	accentColor        = color.RGBA{219, 172, 52, 255}
	dangerColor        = color.RGBA{214, 74, 72, 255}
	successColor       = color.RGBA{106, 184, 118, 255}
	cardBorderColor    = color.RGBA{198, 198, 198, 255}
	cardFaceColor      = color.RGBA{248, 248, 245, 255}
	cardBackColor      = color.RGBA{40, 65, 120, 255}
)

type Card struct {
	rank  string
	suit  string
	value int
}

type Button struct {
	id      string
	x       int
	y       int
	w       int
	h       int
	label   string
	visible bool
	primary bool
}

type dealRequest struct {
	recipient string
	reveal    bool
}

type CardSprite struct {
	card        Card
	x           float64
	y           float64
	targetX     float64
	targetY     float64
	scale       float64
	targetScale float64
	reveal      bool
}

type Game struct {
	deck          []Card
	player        []Card
	dealer        []Card
	playerSprites []*CardSprite
	dealerSprites []*CardSprite
	dealQueue     []dealRequest
	dealTimer     int
	state         string
	message       string
	detail        string
	lastMouse     bool
	face          font.Face
	balance       int
	bet           int
	minBet        int
	buttons       []*Button
	doubleUsed    bool
	audioCtx      *audio.Context
	flipSound     []byte
	winSound      []byte
	winSoundAt    time.Time
}

var (
	cardFaceCache  = map[string]*ebiten.Image{}
	cachedCardBack *ebiten.Image
	cardShadow     *ebiten.Image
	cachedBg       *ebiten.Image
)

func newDeck() []Card {
	suits := []string{"Coeur", "Carreau", "Trefle", "Pique"}
	ranks := []struct {
		name  string
		value int
	}{
		{"2", 2}, {"3", 3}, {"4", 4}, {"5", 5}, {"6", 6}, {"7", 7}, {"8", 8}, {"9", 9}, {"10", 10}, {"Valet", 10}, {"Dame", 10}, {"Roi", 10}, {"As", 11},
	}
	deck := make([]Card, 0, 52)
	for _, s := range suits {
		for _, r := range ranks {
			deck = append(deck, Card{rank: r.name, suit: s, value: r.value})
		}
	}
	rand.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	return deck
}

func drawCardFrom(deck *[]Card) Card {
	card := (*deck)[0]
	*deck = (*deck)[1:]
	return card
}

func score(hand []Card) int {
	sum := 0
	aces := 0
	for _, c := range hand {
		sum += c.value
		if c.rank == "As" {
			aces++
		}
	}
	for sum > 21 && aces > 0 {
		sum -= 10
		aces--
	}
	return sum
}

func newGame() *Game {
	panelX := panelStartX
	g := &Game{
		face:    basicfont.Face7x13,
		minBet:  5,
		balance: 100,
	}
	g.audioCtx = audio.NewContext(audioSampleRate)
	g.flipSound = loadSoundData(flipSoundPath)
	g.winSound = loadSoundData(winSoundPath)
	g.buttons = []*Button{
		{id: "betMinus25", x: panelX + 10, y: 140, w: 70, h: 44, label: "-25"},
		{id: "betMinus5", x: panelX + 90, y: 140, w: 70, h: 44, label: "-5"},
		{id: "betPlus5", x: panelX + 170, y: 140, w: 70, h: 44, label: "+5"},
		{id: "betPlus25", x: panelX + 10, y: 196, w: 70, h: 44, label: "+25"},
		{id: "betPlus50", x: panelX + 90, y: 196, w: 70, h: 44, label: "+50"},
		{id: "betMax", x: panelX + 170, y: 196, w: 70, h: 44, label: "Max"},
		{id: "betClear", x: panelX + 10, y: 252, w: 110, h: 44, label: "Effacer"},
		{id: "deal", x: panelX + 10, y: 336, w: 230, h: 60, label: "Distribuer", primary: true},
		{id: "hit", x: panelX + 10, y: 220, w: 230, h: 60, label: "Piocher", primary: true},
		{id: "stand", x: panelX + 10, y: 286, w: 230, h: 60, label: "Rester"},
		{id: "double", x: panelX + 10, y: 352, w: 230, h: 60, label: "Doubler"},
		{id: "newRound", x: panelX + 10, y: 352, w: 230, h: 60, label: "Nouvelle main", primary: true},
	}
	g.prepareBetting()
	return g
}

func (g *Game) prepareBetting() {
	g.deck = nil
	g.player = nil
	g.dealer = nil
	g.playerSprites = nil
	g.dealerSprites = nil
	g.dealQueue = nil
	g.dealTimer = 0
	g.doubleUsed = false
	g.winSoundAt = time.Time{}
	g.state = stateBet
	if g.balance == 0 {
		g.bet = 0
		g.message = "Solde epuise"
		g.detail = "Rechargez la table"
	} else {
		if g.bet == 0 {
			g.bet = g.minBet
		}
		if g.bet > g.balance {
			g.bet = g.balance
		}
		if g.balance < g.minBet && g.bet > g.balance {
			g.bet = g.balance
		}
		g.message = "Ajustez votre mise"
		g.refreshBetDetail()
	}
	g.updateButtons()
}

func (g *Game) refreshBetDetail() {
	g.detail = "Mise actuelle: " + strconv.Itoa(g.bet) + " $ | Solde: " + strconv.Itoa(g.balance) + " $"
}

func (g *Game) updateButtons() {
	currentScore := score(g.player)
	for _, b := range g.buttons {
		switch b.id {
		case "betMinus25", "betMinus5", "betPlus5", "betPlus25", "betPlus50", "betMax", "betClear", "deal":
			b.visible = g.state == stateBet && g.balance > 0
		case "hit":
			b.visible = g.state == statePlayer && currentScore < 21
		case "stand":
			b.visible = g.state == statePlayer
		case "double":
			b.visible = g.state == statePlayer && !g.doubleUsed && len(g.player) == 2 && g.balance >= g.bet && currentScore < 21
		case "newRound":
			b.visible = g.state == stateEnd
		default:
			b.visible = false
		}
	}
}

func (g *Game) handleButton(id string) {
	switch id {
	case "betMinus25":
		g.adjustBet(-25)
	case "betMinus5":
		g.adjustBet(-5)
	case "betPlus5":
		g.adjustBet(5)
	case "betPlus25":
		g.adjustBet(25)
	case "betPlus50":
		g.adjustBet(50)
	case "betMax":
		g.setBetToMax()
	case "betClear":
		g.clearBet()
	case "deal":
		g.beginDeal()
	case "hit":
		g.playerHit()
	case "stand":
		g.playerStand()
	case "double":
		g.playerDouble()
	case "newRound":
		g.prepareBetting()
	}
}

func (g *Game) adjustBet(delta int) {
	if g.state != stateBet {
		return
	}
	g.bet += delta
	if g.bet < 0 {
		g.bet = 0
	}
	if g.bet > g.balance {
		g.bet = g.balance
	}
	if g.bet < g.minBet && g.bet != 0 && g.balance >= g.minBet {
		g.bet = g.minBet
	}
	if g.balance < g.minBet && g.bet > g.balance {
		g.bet = g.balance
	}
	g.refreshBetDetail()
}

func (g *Game) queueDeal(recipient string, reveal bool) {
	g.dealQueue = append(g.dealQueue, dealRequest{recipient: recipient, reveal: reveal})
}

func loadSoundData(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		log.Printf("son indisponible (%s): %v", path, err)
		return nil
	}
	defer f.Close()

	stream, err := mp3.DecodeWithSampleRate(audioSampleRate, f)
	if err != nil {
		log.Printf("erreur lecture mp3 (%s): %v", path, err)
		return nil
	}

	data, err := io.ReadAll(stream)
	if err != nil {
		log.Printf("erreur chargement audio (%s): %v", path, err)
		return nil
	}
	return data
}

func (g *Game) playSound(data []byte, volume float64) {
	if g.audioCtx == nil || data == nil {
		return
	}
	p := audio.NewPlayerFromBytes(g.audioCtx, data)
	p.SetVolume(volume)
	p.Play()
}

func (g *Game) playFlip() {
	g.playSound(g.flipSound, 0.7)
}

func (g *Game) playWin() {
	g.playSound(g.winSound, 0.85)
}

func (g *Game) delayWinSound(d time.Duration) {
	if d <= 0 {
		g.winSoundAt = time.Time{}
		g.playWin()
		return
	}
	g.winSoundAt = time.Now().Add(d)
}

func (g *Game) processWinSound() {
	if g.winSoundAt.IsZero() {
		return
	}
	if time.Now().Before(g.winSoundAt) {
		return
	}
	g.winSoundAt = time.Time{}
	g.playWin()
}

func (g *Game) setBetToMax() {
	if g.state != stateBet {
		return
	}
	g.bet = g.balance
	g.refreshBetDetail()
}

func (g *Game) clearBet() {
	if g.state != stateBet {
		return
	}
	g.bet = 0
	g.refreshBetDetail()
}

func (g *Game) beginDeal() {
	if g.state != stateBet || g.balance == 0 {
		return
	}
	if g.bet <= 0 {
		g.message = "Choisissez une mise valide"
		g.refreshBetDetail()
		return
	}
	if g.bet > g.balance {
		g.message = "Mise superieure au solde"
		g.refreshBetDetail()
		return
	}
	g.balance -= g.bet
	g.deck = newDeck()
	g.player = nil
	g.dealer = nil
	g.playerSprites = nil
	g.dealerSprites = nil
	g.dealQueue = nil
	g.dealTimer = 0
	g.doubleUsed = false
	g.queueDeal("dealer", false)
	g.queueDeal("player", true)
	g.queueDeal("dealer", true)
	g.queueDeal("player", true)
	g.state = stateDealing
	g.message = "Distribution en cours..."
	g.detail = ""
	g.updateButtons()
}

func (g *Game) dealPlayerCard(reveal bool) Card {
	card := drawCardFrom(&g.deck)
	g.player = append(g.player, card)
	sprite := &CardSprite{card: card, x: float64(deckOriginX), y: float64(deckOriginY), targetX: float64(deckOriginX), targetY: float64(deckOriginY), scale: 0.72, targetScale: 1, reveal: reveal}
	g.playerSprites = append(g.playerSprites, sprite)
	g.updateSpriteTargets()
	g.playFlip()
	return card
}

func (g *Game) dealDealerCard(reveal bool) Card {
	card := drawCardFrom(&g.deck)
	g.dealer = append(g.dealer, card)
	sprite := &CardSprite{card: card, x: float64(deckOriginX), y: float64(deckOriginY), targetX: float64(deckOriginX), targetY: float64(deckOriginY), scale: 0.72, targetScale: 1, reveal: reveal}
	g.dealerSprites = append(g.dealerSprites, sprite)
	g.updateSpriteTargets()
	g.playFlip()
	return card
}

func (g *Game) handleNaturals() bool {
	if len(g.player) < 2 || len(g.dealer) < 2 {
		return false
	}
	playerScore := score(g.player)
	dealerScore := score(g.dealer)
	playerBJ := playerScore == 21
	dealerBJ := dealerScore == 21
	if !playerBJ && !dealerBJ {
		return false
	}
	switch {
	case playerBJ && dealerBJ:
		g.conclude("push", "Blackjack pour les deux")
	case playerBJ:
		g.conclude("player-blackjack", "Blackjack joueur")
	case dealerBJ:
		g.conclude("dealer-win", "Blackjack banque")
	}
	g.revealDealer()
	return true
}

func (g *Game) playerHit() {
	if g.state != statePlayer {
		return
	}
	g.dealPlayerCard(true)
	g.doubleUsed = true
	total := score(g.player)
	if total > 21 {
		g.conclude("dealer-win", "Vous depassez 21")
		return
	}
	g.message = "Votre tour"
	g.detail = "Score joueur: " + strconv.Itoa(total) + " pts"
	g.updateButtons()
}

func (g *Game) playerStand() {
	if g.state != statePlayer {
		return
	}
	g.state = stateDealer
	g.message = "Tour de la banque"
	g.revealDealer()
	g.updateButtons()
	g.dealerPlay()
}

func (g *Game) playerDouble() {
	if g.state != statePlayer || len(g.player) != 2 || g.doubleUsed {
		return
	}
	if g.balance < g.bet {
		g.message = "Solde insuffisant pour doubler"
		return
	}
	g.balance -= g.bet
	g.bet *= 2
	g.doubleUsed = true
	g.dealPlayerCard(true)
	total := score(g.player)
	if total > 21 {
		g.conclude("dealer-win", "Vous depassez 21 apres avoir double")
		return
	}
	g.message = "Vous doublez"
	g.detail = "Score joueur: " + strconv.Itoa(total) + " pts"
	g.playerStand()
}

func (g *Game) dealerPlay() {
	for score(g.dealer) < 17 {
		g.dealDealerCard(true)
	}
	dealerScore := score(g.dealer)
	playerScore := score(g.player)
	switch {
	case dealerScore > 21:
		g.conclude("player-win", "La banque depasse 21")
	case dealerScore > playerScore:
		g.conclude("dealer-win", "La banque gagne")
	case dealerScore < playerScore:
		g.conclude("player-win", "Vous gagnez")
	default:
		g.conclude("push", "Egalite")
	}
}

func (g *Game) conclude(result, msg string) {
	if msg != "" {
		g.message = msg
	}
	g.winSoundAt = time.Time{}
	switch result {
	case "player-blackjack":
		gain := (g.bet * 3) / 2
		g.balance += g.bet + gain
		g.detail = "Gain: +" + strconv.Itoa(gain) + " $ | Solde: " + strconv.Itoa(g.balance) + " $"
		g.delayWinSound(2 * time.Second)
	case "player-win":
		gain := g.bet
		g.balance += g.bet * 2
		g.detail = "Gain: +" + strconv.Itoa(gain) + " $ | Solde: " + strconv.Itoa(g.balance) + " $"
		g.delayWinSound(2 * time.Second)
	case "dealer-win":
		g.detail = "Perte: -" + strconv.Itoa(g.bet) + " $ | Solde: " + strconv.Itoa(g.balance) + " $"
	case "push":
		g.balance += g.bet
		g.detail = "Mise rendue | Solde: " + strconv.Itoa(g.balance) + " $"
	}
	g.state = stateEnd
	g.revealDealer()
	g.updateButtons()
}

func (g *Game) revealDealer() {
	for _, sprite := range g.dealerSprites {
		sprite.reveal = true
	}
}

func (g *Game) Update() error {
	if g.state == "" {
		g.prepareBetting()
	}
	left := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	click := left && !g.lastMouse
	g.lastMouse = left
	if click {
		x, y := ebiten.CursorPosition()
		for _, b := range g.buttons {
			if b.visible && pointInButton(b, x, y) {
				g.handleButton(b.id)
				break
			}
		}
	}
	g.processDealQueue()
	g.animateCards()
	g.processWinSound()
	return nil
}

func pointInButton(b *Button, x, y int) bool {
	return x >= b.x && x <= b.x+b.w && y >= b.y && y <= b.y+b.h
}

func (g *Game) animateCards() {
	g.updateSpriteTargets()
	animateSprites(g.playerSprites)
	animateSprites(g.dealerSprites)
}

func (g *Game) processDealQueue() {
	if g.dealTimer > 0 {
		g.dealTimer--
		return
	}
	if len(g.dealQueue) == 0 {
		if g.state == stateDealing && g.allHandsSettled() && len(g.player) >= 2 && len(g.dealer) >= 2 {
			g.finishInitialDeal()
		}
		return
	}
	req := g.dealQueue[0]
	g.dealQueue = g.dealQueue[1:]
	if req.recipient == "player" {
		g.dealPlayerCard(req.reveal)
	} else {
		g.dealDealerCard(req.reveal)
	}
	g.dealTimer = 18
}

func (g *Game) finishInitialDeal() {
	if g.state != stateDealing {
		return
	}
	g.state = statePlayer
	g.message = "Votre tour"
	g.detail = "Score joueur: " + strconv.Itoa(score(g.player)) + " pts"
	g.updateButtons()
	if g.handleNaturals() {
		return
	}
}

func (g *Game) allHandsSettled() bool {
	return spritesSettled(g.playerSprites) && spritesSettled(g.dealerSprites)
}

func spritesSettled(list []*CardSprite) bool {
	for _, s := range list {
		if math.Abs(s.x-s.targetX) > 1 || math.Abs(s.y-s.targetY) > 1 {
			return false
		}
	}
	return true
}

func animateSprites(list []*CardSprite) {
	for _, s := range list {
		s.x += (s.targetX - s.x) * animationLerp
		s.y += (s.targetY - s.y) * animationLerp
		if math.Abs(s.targetX-s.x) < 0.4 {
			s.x = s.targetX
		}
		if math.Abs(s.targetY-s.y) < 0.4 {
			s.y = s.targetY
		}
		s.scale += (s.targetScale - s.scale) * scaleLerp
		if math.Abs(s.targetScale-s.scale) < 0.01 {
			s.scale = s.targetScale
		}
	}
}

func (g *Game) updateSpriteTargets() {
	g.updateHandTargets(g.playerSprites, tableCenterX, playerRowY)
	g.updateHandTargets(g.dealerSprites, tableCenterX, dealerRowY)
}

func (g *Game) updateHandTargets(list []*CardSprite, centerX, y int) {
	if len(list) == 0 {
		return
	}
	spacing := cardSpacing
	if len(list) > 5 {
		spacing = 26
	}
	totalWidth := cardWidth
	if len(list) > 1 {
		totalWidth += spacing * (len(list) - 1)
	}
	start := centerX - totalWidth/2
	for i, sprite := range list {
		sprite.targetX = float64(start + i*spacing)
		sprite.targetY = float64(y)
		sprite.targetScale = 1
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	drawBackground(screen)
	g.drawPanel(screen)
	g.drawHeader(screen)
	g.drawHands(screen)
	g.drawMessage(screen)
	g.drawButtons(screen)
}

func drawBackground(screen *ebiten.Image) {
	bg := backgroundImage()
	if bg != nil {
		screen.DrawImage(bg, nil)
	}
}

func backgroundImage() *ebiten.Image {
	if cachedBg != nil {
		return cachedBg
	}
	img := ebiten.NewImage(windowWidth, windowHeight)
	img.Fill(tableColor)
	vector.DrawFilledRect(img, 0, 0, tableCenterX*2, 100, tableHighlight, true)
	vector.DrawFilledRect(img, 0, 100, tableCenterX*2, 6, accentColor, true)
	vector.DrawFilledRect(img, 40, 130, 560, 300, tableShadow, true)
	vector.DrawFilledRect(img, 32, 122, 576, 316, tableGlow, true)
	cachedBg = img
	return cachedBg
}

func (g *Game) drawHeader(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, 40, 36, 560, 60, bannerColor, true)
	vector.StrokeRect(screen, 40, 36, 560, 60, 2, bannerBorder, true)
	drawTextScaled(screen, g.face, "Blackjack Royal", 56, 48, textMain, 1.8)
	drawTextScaled(screen, g.face, "Solde: "+strconv.Itoa(g.balance)+" $", 360, 48, textMain, 1.4)
	drawTextScaled(screen, g.face, "Mise: "+strconv.Itoa(g.bet)+" $", 360, 72, textMuted, 1.2)
}

func (g *Game) drawPanel(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, panelStartX, 0, panelWidth, windowHeight, panelColor, true)
	vector.StrokeRect(screen, panelStartX, 0, panelWidth, windowHeight, 2, panelBorder, true)
	vector.DrawFilledRect(screen, panelStartX+16, 32, panelWidth-32, 88, panelAccent, true)
	drawTextScaled(screen, g.face, "Table de mise", panelStartX+32, 48, accentColor, 1.5)
	drawTextScaled(screen, g.face, "Etat: "+stateLabel(g.state), panelStartX+32, 74, textMain, 1.3)
	drawTextScaled(screen, g.face, "Carte visible: "+g.visibleDealerCard(), panelStartX+32, 96, textMuted, 1.1)
}

func (g *Game) drawHands(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, 50, 160, 180, 60, scoreBoxColor, true)
	drawTextScaled(screen, g.face, "Banque", 64, 170, textMain, 1.5)
	dealerScore := "?"
	if g.state != statePlayer && len(g.dealer) > 0 {
		dealerScore = strconv.Itoa(score(g.dealer))
	}
	drawTextScaled(screen, g.face, "Score: "+dealerScore, 64, 194, textMuted, 1.2)
	vector.DrawFilledRect(screen, 50, 330, 180, 60, scoreBoxColor, true)
	drawTextScaled(screen, g.face, "Joueur", 64, 340, textMain, 1.5)
	drawTextScaled(screen, g.face, "Score: "+strconv.Itoa(score(g.player)), 64, 364, textMuted, 1.2)
	drawHand(screen, g.face, g.dealerSprites)
	drawHand(screen, g.face, g.playerSprites)
}

func (g *Game) drawMessage(screen *ebiten.Image) {
	boxX := panelStartX + 20
	boxY := windowHeight - 120
	boxW := panelWidth - 40
	boxH := 96
	vector.DrawFilledRect(screen, float32(boxX), float32(boxY), float32(boxW), float32(boxH), messageBoxColor, true)
	drawTextScaled(screen, g.face, g.message, boxX+16, boxY+16, textMain, 1.4)
	if g.detail != "" {
		highlight := textMuted
		if g.state == stateEnd {
			if g.balance == 0 {
				highlight = dangerColor
			} else if len(g.player) > 0 && score(g.player) >= 21 {
				highlight = dangerColor
			} else if g.message == "Vous gagnez" || g.message == "La banque depasse 21" || g.message == "Blackjack joueur" {
				highlight = successColor
			}
		}
		drawTextScaled(screen, g.face, g.detail, boxX+16, boxY+44, highlight, 1.15)
	}
}

func (g *Game) drawButtons(screen *ebiten.Image) {
	mx, my := ebiten.CursorPosition()
	for _, b := range g.buttons {
		if !b.visible {
			continue
		}
		hover := pointInButton(b, mx, my)
		drawButton(screen, g.face, b, hover)
	}
}

func stateLabel(state string) string {
	switch state {
	case stateBet:
		return "Phase de mise"
	case stateDealing:
		return "Distribution"
	case statePlayer:
		return "Tour du joueur"
	case stateDealer:
		return "Tour de la banque"
	case stateEnd:
		return "Main terminee"
	default:
		return "En attente"
	}
}

func (g *Game) visibleDealerCard() string {
	if len(g.dealer) == 0 {
		return "-"
	}
	switch g.state {
	case statePlayer:
		if len(g.dealerSprites) > 1 {
			c := g.dealerSprites[1]
			return c.card.rank + " " + shortSuit(c.card.suit)
		}
		return "-"
	case stateDealer, stateEnd:
		return strconv.Itoa(score(g.dealer)) + " pts"
	default:
		return "-"
	}
}

func drawButton(screen *ebiten.Image, face font.Face, b *Button, hover bool) {
	var base color.Color
	var over color.Color
	if b.primary {
		base = buttonPrimary
		over = buttonPrimaryHover
	} else {
		base = buttonSurface
		over = buttonSurfaceHover
	}
	fill := base
	if hover {
		fill = over
	}
	vector.DrawFilledRect(screen, float32(b.x), float32(b.y), float32(b.w), float32(b.h), fill, true)
	vector.StrokeRect(screen, float32(b.x), float32(b.y), float32(b.w), float32(b.h), 2, color.RGBA{0, 0, 0, 110}, true)
	drawTextCenteredScaled(screen, face, b.label, b.x+b.w/2, b.y+b.h/2, textMain, 1.3)
}

func drawHand(screen *ebiten.Image, face font.Face, sprites []*CardSprite) {
	for _, sprite := range sprites {
		drawCardSprite(screen, face, sprite)
	}
}

func drawCardSprite(screen *ebiten.Image, face font.Face, sprite *CardSprite) {
	scale := sprite.scale
	if scale < 0.72 {
		scale = 0.72
	}
	offsetX := sprite.x + (1-scale)*float64(cardWidth)/2
	offsetY := sprite.y + (1-scale)*float64(cardHeight)/2
	drawCardShadow(screen, offsetX, offsetY, scale)
	var img *ebiten.Image
	if sprite.reveal {
		img = cardFaceImage(face, sprite.card)
	} else {
		img = cardBackImage()
	}
	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(offsetX, offsetY)
	screen.DrawImage(img, opts)
}

func cardFaceImage(face font.Face, c Card) *ebiten.Image {
	key := c.rank + ":" + c.suit
	if img, ok := cardFaceCache[key]; ok {
		return img
	}
	img := ebiten.NewImage(cardWidth, cardHeight)
	img.Fill(cardFaceColor)
	vector.StrokeRect(img, 2, 2, float32(cardWidth-4), float32(cardHeight-4), 2, cardBorderColor, true)
	tone := suitColor(c.suit)
	text.Draw(img, c.rank, face, 18, 38, tone)
	text.Draw(img, shortSuit(c.suit), face, 18, 60, tone)
	drawTextRight(img, face, c.rank, cardWidth-18, cardHeight-24, tone)
	drawTextRight(img, face, shortSuit(c.suit), cardWidth-18, cardHeight-46, tone)
	cardFaceCache[key] = img
	return img
}

func cardBackImage() *ebiten.Image {
	if cachedCardBack != nil {
		return cachedCardBack
	}
	img := ebiten.NewImage(cardWidth, cardHeight)
	img.Fill(cardBackColor)
	for i := 0; i < cardWidth; i += 12 {
		vector.DrawFilledRect(img, float32(i), 0, 6, float32(cardHeight), color.RGBA{58, 90, 150, 255}, true)
	}
	vector.StrokeRect(img, 2, 2, float32(cardWidth-4), float32(cardHeight-4), 2, color.RGBA{230, 230, 230, 255}, true)
	cachedCardBack = img
	return cachedCardBack
}

func drawCardShadow(screen *ebiten.Image, x, y, scale float64) {
	if cardShadow == nil {
		cardShadow = ebiten.NewImage(cardWidth, cardHeight)
		cardShadow.Fill(color.Black)
	}
	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(x+6*scale, y+8*scale)
	opts.ColorM.Scale(0, 0, 0, 0.32)
	screen.DrawImage(cardShadow, opts)
}

func drawTextRight(dst *ebiten.Image, face font.Face, msg string, x, y int, clr color.Color) {
	bounds := text.BoundString(face, msg)
	width := bounds.Dx()
	text.Draw(dst, msg, face, x-width-bounds.Min.X, y, clr)
}

func drawTextScaled(dst *ebiten.Image, face font.Face, msg string, x, y int, clr color.Color, scale float64) {
	bounds := text.BoundString(face, msg)
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = int(float64(face.Metrics().Height.Round()))
	}
	img := ebiten.NewImage(w, h)
	text.Draw(img, msg, face, -bounds.Min.X, -bounds.Min.Y, clr)
	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(float64(x), float64(y))
	dst.DrawImage(img, opts)
}

func drawTextCenteredScaled(dst *ebiten.Image, face font.Face, msg string, cx, cy int, clr color.Color, scale float64) {
	bounds := text.BoundString(face, msg)
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = face.Metrics().Height.Round()
	}
	widthScaled := int(float64(w) * scale)
	heightScaled := int(float64(h) * scale)
	x := cx - widthScaled/2
	y := cy - heightScaled/2
	x -= int(float64(bounds.Min.X) * scale)
	y -= int(float64(bounds.Min.Y) * scale)
	drawTextScaled(dst, face, msg, x, y, clr, scale)
}

func suitColor(s string) color.Color {
	switch s {
	case "Coeur", "Carreau":
		return color.RGBA{198, 42, 50, 255}
	default:
		return color.RGBA{24, 24, 24, 255}
	}
}

func shortSuit(s string) string {
	switch s {
	case "Coeur":
		return "C"
	case "Carreau":
		return "D"
	case "Trefle":
		return "T"
	case "Pique":
		return "P"
	default:
		return s
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return windowWidth, windowHeight
}

func main() {
	rand.Seed(time.Now().UnixNano())
	game := newGame()
	ebiten.SetWindowSize(windowWidth, windowHeight)
	ebiten.SetWindowTitle("Blackjack Royal")
	if err := ebiten.RunGame(game); err != nil {
		panic(err)
	}
}
