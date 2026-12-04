package admission

import (
	"errors"
	"fmt"
	"time"
)

// CompatSource provides interface-compatibility samples, e.g. the
// local mock.
type CompatSource interface {
	CompatReport(supplierID string) (*CompatReport, error)
}

// Service drives the admission review lifecycle on top of a Store.
type Service struct {
	store  *Store
	compat CompatSource
	now    func() time.Time
}

func NewService(store *Store, compat CompatSource) *Service {
	return &Service{store: store, compat: compat, now: time.Now}
}

var (
	ErrReviewClosed   = errors.New("review is closed")
	ErrReviewOpen     = errors.New("review is still open")
	ErrNotEligible    = errors.New("supplier is not eligible")
	ErrUnsigned       = errors.New("exception requires a responsible lead signature")
	ErrStaleSelection = errors.New("selection does not match the current review version")
)

// CreateReview opens a new review at version 1.
func (s *Service) CreateReview(id string, req Requirements, supplierIDs []string) (Review, error) {
	unlock := s.store.Lock()
	defer unlock()
	reviews, err := s.store.LoadReviews()
	if err != nil {
		return Review{}, err
	}
	if _, err := findReview(reviews, id); err == nil {
		return Review{}, fmt.Errorf("review %s already exists", id)
	}
	r := Review{
		ID:           id,
		Version:      1,
		Status:       StatusOpen,
		Requirements: req,
		SupplierIDs:  supplierIDs,
		UpdatedAt:    s.now(),
	}
	reviews = append(reviews, r)
	return r, s.store.SaveReviews(reviews)
}

// UpsertSupplier registers or replaces a supplier.
func (s *Service) UpsertSupplier(sup Supplier) error {
	unlock := s.store.Lock()
	defer unlock()
	suppliers, err := s.store.LoadSuppliers()
	if err != nil {
		return err
	}
	if i, err := findSupplier(suppliers, sup.ID); err == nil {
		suppliers[i] = sup
	} else {
		suppliers = append(suppliers, sup)
	}
	return s.store.SaveSuppliers(suppliers)
}

// Evaluate runs the comparison for every supplier in the review.
// Compatibility samples come from the local mock; missing evidence is
// appended to missing_evidence.json and never defaulted.
func (s *Service) Evaluate(reviewID string) (Review, error) {
	unlock := s.store.Lock()
	defer unlock()
	reviews, err := s.store.LoadReviews()
	if err != nil {
		return Review{}, err
	}
	ri, err := findReview(reviews, reviewID)
	if err != nil {
		return Review{}, err
	}
	review := reviews[ri]
	if review.Status != StatusOpen {
		return Review{}, ErrReviewClosed
	}
	suppliers, err := s.store.LoadSuppliers()
	if err != nil {
		return Review{}, err
	}
	exceptions, err := s.store.LoadExceptions()
	if err != nil {
		return Review{}, err
	}
	missing, err := s.store.LoadMissingEvidence()
	if err != nil {
		return Review{}, err
	}
	review.Results = nil
	for _, supID := range review.SupplierIDs {
		si, err := findSupplier(suppliers, supID)
		if err != nil {
			return Review{}, err
		}
		sup := suppliers[si]
		if sup.Evidence.Compatibility == nil && s.compat != nil {
			if report, err := s.compat.CompatReport(sup.ID); err == nil {
				sup.Evidence.Compatibility = report
			}
		}
		res := EvaluateSupplier(review.Requirements, sup)
		for _, o := range res.Outcomes {
			if o.Status == OutcomeMissing {
				missing = append(missing, MissingEvidence{
					ReviewID:   review.ID,
					SupplierID: sup.ID,
					Dimension:  o.Dimension,
					RecordedAt: s.now(),
				})
			}
		}
		var reviewExceptions []Exception
		for _, e := range exceptions {
			if e.ReviewID == review.ID {
				reviewExceptions = append(reviewExceptions, e)
			}
		}
		res = ApplyExceptions(res, reviewExceptions)
		review.Results = append(review.Results, res)
	}
	review.UpdatedAt = s.now()
	reviews[ri] = review
	if err := s.store.SaveReviews(reviews); err != nil {
		return Review{}, err
	}
	return review, s.store.SaveMissingEvidence(missing)
}

// Close marks the review closed so a selection can be decided.
func (s *Service) Close(reviewID string) (Review, error) {
	unlock := s.store.Lock()
	defer unlock()
	reviews, err := s.store.LoadReviews()
	if err != nil {
		return Review{}, err
	}
	ri, err := findReview(reviews, reviewID)
	if err != nil {
		return Review{}, err
	}
	reviews[ri].Status = StatusClosed
	reviews[ri].UpdatedAt = s.now()
	return reviews[ri], s.store.SaveReviews(reviews)
}

// Select binds a supplier to the current, closed review version.
func (s *Service) Select(reviewID, supplierID string) (Selection, error) {
	unlock := s.store.Lock()
	defer unlock()
	reviews, err := s.store.LoadReviews()
	if err != nil {
		return Selection{}, err
	}
	ri, err := findReview(reviews, reviewID)
	if err != nil {
		return Selection{}, err
	}
	review := reviews[ri]
	if review.Status != StatusClosed {
		return Selection{}, ErrReviewOpen
	}
	eligible := false
	for _, res := range review.Results {
		if res.SupplierID == supplierID {
			eligible = res.Eligible
		}
	}
	if !eligible {
		return Selection{}, ErrNotEligible
	}
	sel := Selection{
		SupplierID:    supplierID,
		ReviewID:      review.ID,
		ReviewVersion: review.Version,
		DecidedAt:     s.now(),
	}
	reviews[ri].Selection = &sel
	reviews[ri].UpdatedAt = s.now()
	return sel, s.store.SaveReviews(reviews)
}

// Reopen puts a closed review back into open state and bumps its
// version, invalidating any selection bound to an older version.
func (s *Service) Reopen(reviewID string) (Review, error) {
	unlock := s.store.Lock()
	defer unlock()
	return s.reopenLocked(reviewID)
}

func (s *Service) reopenLocked(reviewID string) (Review, error) {
	reviews, err := s.store.LoadReviews()
	if err != nil {
		return Review{}, err
	}
	ri, err := findReview(reviews, reviewID)
	if err != nil {
		return Review{}, err
	}
	reviews[ri].Status = StatusOpen
	reviews[ri].Version++
	reviews[ri].UpdatedAt = s.now()
	return reviews[ri], s.store.SaveReviews(reviews)
}

// UpdateCapabilities replaces a supplier's capability evidence and
// reopens every review that includes the supplier.
func (s *Service) UpdateCapabilities(supplierID string, capabilities []string) ([]string, error) {
	unlock := s.store.Lock()
	defer unlock()
	suppliers, err := s.store.LoadSuppliers()
	if err != nil {
		return nil, err
	}
	si, err := findSupplier(suppliers, supplierID)
	if err != nil {
		return nil, err
	}
	suppliers[si].Evidence.Capabilities = capabilities
	if err := s.store.SaveSuppliers(suppliers); err != nil {
		return nil, err
	}
	reviews, err := s.store.LoadReviews()
	if err != nil {
		return nil, err
	}
	var reopened []string
	for _, r := range reviews {
		for _, id := range r.SupplierIDs {
			if id == supplierID && r.Status == StatusClosed {
				if _, err := s.reopenLocked(r.ID); err != nil {
					return nil, err
				}
				reopened = append(reopened, r.ID)
			}
		}
	}
	return reopened, nil
}

// AddException records a manual exception. It is rejected without a
// responsible lead's signature.
func (s *Service) AddException(e Exception) (Exception, error) {
	if e.SignedBy == "" {
		return Exception{}, ErrUnsigned
	}
	unlock := s.store.Lock()
	defer unlock()
	exceptions, err := s.store.LoadExceptions()
	if err != nil {
		return Exception{}, err
	}
	e.SignedAt = s.now()
	exceptions = append(exceptions, e)
	return e, s.store.SaveExceptions(exceptions)
}

// AdmissionView is what the admission page reads.
type AdmissionView struct {
	Review          Review            `json:"review"`
	SelectionValid  bool              `json:"selectionValid"`
	Exceptions      []Exception       `json:"exceptions"`
	MissingEvidence []MissingEvidence `json:"missingEvidence"`
}

// Admission returns the readable admission state for a review. A
// selection is valid only while it matches the current review version
// and the review is closed.
func (s *Service) Admission(reviewID string) (AdmissionView, error) {
	unlock := s.store.Lock()
	defer unlock()
	reviews, err := s.store.LoadReviews()
	if err != nil {
		return AdmissionView{}, err
	}
	ri, err := findReview(reviews, reviewID)
	if err != nil {
		return AdmissionView{}, err
	}
	review := reviews[ri]
	exceptions, err := s.store.LoadExceptions()
	if err != nil {
		return AdmissionView{}, err
	}
	missing, err := s.store.LoadMissingEvidence()
	if err != nil {
		return AdmissionView{}, err
	}
	view := AdmissionView{Review: review}
	if review.Selection != nil {
		view.SelectionValid = review.Selection.ReviewVersion == review.Version && review.Status == StatusClosed
	}
	for _, e := range exceptions {
		if e.ReviewID == reviewID {
			view.Exceptions = append(view.Exceptions, e)
		}
	}
	for _, m := range missing {
		if m.ReviewID == reviewID {
			view.MissingEvidence = append(view.MissingEvidence, m)
		}
	}
	return view, nil
}

// ValidSelection returns the selection only if it is bound to the
// review's current version.
func (v AdmissionView) ValidSelection() (*Selection, error) {
	if v.Review.Selection == nil {
		return nil, ErrNotFound
	}
	if !v.SelectionValid {
		return nil, ErrStaleSelection
	}
	return v.Review.Selection, nil
}
