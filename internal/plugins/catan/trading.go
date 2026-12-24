package catan

import "errors"

func validExchange(give, want Resources) bool {
	if give.Total() <= 0 || want.Total() <= 0 {
		return false
	}
	for i, n := range give {
		if n < 0 || want[i] < 0 || n > 0 && want[i] > 0 {
			return false
		}
	}
	return true
}
func bankTrade(s *State, id string, give, want Resources) error {
	if s.Status != StatusAction || s.CurrentPlayer != id || !validExchange(give, want) || !s.Roster[id].Resources.Has(give) || !s.Bank.Has(want) {
		return errors.New("当前无法完成兑换")
	}
	units := 0
	for i, n := range give {
		ratio := portRatio(s, id, i)
		if n%ratio != 0 {
			return errors.New("兑换数量不符合当前港口比例")
		}
		units += n / ratio
	}
	if units != want.Total() {
		return errors.New("兑换数量不匹配")
	}
	for i, n := range give {
		s.Roster[id].Resources[i] -= n
		s.Bank[i] += n
	}
	for i, n := range want {
		s.Bank[i] -= n
		s.Roster[id].Resources[i] += n
	}
	appendAction(s, id, "bank_trade", 0, "完成银行或港口兑换")
	return nil
}
func offerTrade(s *State, id string, give, want Resources) error {
	if s.Status != StatusAction || s.CurrentPlayer != id || !validExchange(give, want) || !s.Roster[id].Resources.Has(give) {
		return errors.New("当前无法发出此报价")
	}
	s.OfferNumber++
	s.Offer = &Offer{ID: s.OfferNumber, PlayerID: id, Give: give, Want: want, Responses: map[string]bool{}}
	appendAction(s, id, "offer_trade", 0, "发出交易报价")
	return nil
}
func respondTrade(s *State, id string, number int, accept bool) error {
	offer := s.Offer
	if s.Status != StatusAction || offer == nil || offer.ID != number || offer.PlayerID == id || s.Roster[id] == nil {
		return errors.New("报价已失效")
	}
	if accept && !s.Roster[id].Resources.Has(offer.Want) {
		return errors.New("资源不足，无法接受报价")
	}
	offer.Responses[id] = accept
	appendAction(s, id, "respond_trade", 0, "回应交易报价")
	return nil
}
func confirmTrade(s *State, id string, number int, other string) error {
	offer := s.Offer
	if s.Status != StatusAction || offer == nil || offer.ID != number || offer.PlayerID != id || other == id || s.Roster[other] == nil || !offer.Responses[other] {
		return errors.New("当前不能与此玩家成交")
	}
	if !s.Roster[id].Resources.Has(offer.Give) || !s.Roster[other].Resources.Has(offer.Want) {
		return errors.New("双方资源已变化，请重新报价")
	}
	for i, n := range offer.Give {
		s.Roster[id].Resources[i] -= n
		s.Roster[other].Resources[i] += n
	}
	for i, n := range offer.Want {
		s.Roster[other].Resources[i] -= n
		s.Roster[id].Resources[i] += n
	}
	s.Offer = nil
	appendAction(s, id, "confirm_trade", 0, "与一位玩家完成交易")
	return nil
}
func cancelTrade(s *State, id string, number int) error {
	if s.Status != StatusAction || s.Offer == nil || s.Offer.ID != number || s.Offer.PlayerID != id {
		return errors.New("报价已失效")
	}
	s.Offer = nil
	return nil
}
